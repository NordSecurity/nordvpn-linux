// NordVPN daemon.
package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	_ "net/http/pprof" // #nosec G108 -- http server is not run in production builds
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/netutil"
	"golang.org/x/sys/unix"
	"google.golang.org/grpc"

	"github.com/NordSecurity/nordvpn-linux/auth"
	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/config/remote"
	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/daemon"
	"github.com/NordSecurity/nordvpn-linux/daemon/device"
	"github.com/NordSecurity/nordvpn-linux/daemon/dns"
	"github.com/NordSecurity/nordvpn-linux/daemon/ens"
	daemonevents "github.com/NordSecurity/nordvpn-linux/daemon/events"
	"github.com/NordSecurity/nordvpn-linux/daemon/firewall"
	"github.com/NordSecurity/nordvpn-linux/daemon/firewall/nft"
	"github.com/NordSecurity/nordvpn-linux/daemon/netstate"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	telemetrypb "github.com/NordSecurity/nordvpn-linux/daemon/pb/telemetry/v1"
	"github.com/NordSecurity/nordvpn-linux/daemon/recents"
	"github.com/NordSecurity/nordvpn-linux/daemon/response"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes/ifgroup"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes/iprule"
	netlinkrouter "github.com/NordSecurity/nordvpn-linux/daemon/routes/netlink"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes/norouter"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes/norule"
	"github.com/NordSecurity/nordvpn-linux/daemon/state"
	"github.com/NordSecurity/nordvpn-linux/daemon/telemetry"
	"github.com/NordSecurity/nordvpn-linux/daemon/vpn"
	"github.com/NordSecurity/nordvpn-linux/daemon/vpn/nordlynx"
	"github.com/NordSecurity/nordvpn-linux/daemon/vpn/openvpn"
	devicekey "github.com/NordSecurity/nordvpn-linux/device_key"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/events/firstopen"
	"github.com/NordSecurity/nordvpn-linux/events/logger"
	"github.com/NordSecurity/nordvpn-linux/events/meshunsetter"
	"github.com/NordSecurity/nordvpn-linux/events/refresher"
	"github.com/NordSecurity/nordvpn-linux/events/subs"
	"github.com/NordSecurity/nordvpn-linux/features"
	grpcmiddleware "github.com/NordSecurity/nordvpn-linux/grpc_middleware"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/ipv6"
	"github.com/NordSecurity/nordvpn-linux/kernel"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/meshnet"
	"github.com/NordSecurity/nordvpn-linux/meshnet/inviter"
	"github.com/NordSecurity/nordvpn-linux/meshnet/mapper"
	meshpb "github.com/NordSecurity/nordvpn-linux/meshnet/pb"
	"github.com/NordSecurity/nordvpn-linux/meshnet/registry"
	"github.com/NordSecurity/nordvpn-linux/nc"
	"github.com/NordSecurity/nordvpn-linux/network"
	"github.com/NordSecurity/nordvpn-linux/networker"
	"github.com/NordSecurity/nordvpn-linux/norduser"
	norduserservice "github.com/NordSecurity/nordvpn-linux/norduser/service"
	"github.com/NordSecurity/nordvpn-linux/request"
	"github.com/NordSecurity/nordvpn-linux/sharedctx"
	"github.com/NordSecurity/nordvpn-linux/snapconf"
	"github.com/NordSecurity/nordvpn-linux/sysinfo"
)

// Values set when building the application
var (
	Salt        = ""
	Version     = "0.0.0"
	Environment = ""
	Arch        = ""
	DebArch     = ""
	RpmArch     = ""
	Port        = 6960
	ConnType    = "unix"
	ConnURL     = internal.DaemonSocket
	RemotePath  = ""
)

// Environment constants
const (
	EnvKeyPath = "PATH"
	EnvValPath = ":/bin:/sbin:/usr/bin:/usr/sbin"
	// EnvIgnoreHeaderValidation can only be used in `dev` builds. Setting this to `1` makes
	// API client to ignore X-headers. This makes setting up MITM proxies up possible. This
	// should not be used for regular usage.
	EnvIgnoreHeaderValidation = "IGNORE_HEADER_VALIDATION"
	EnvNordCdnUrl             = "NORD_CDN_URL"
)

func init() {
	runtime.GOMAXPROCS(runtime.NumCPU())
	// set PATH env for cli
	currentHost := os.Getenv(EnvKeyPath)
	_ = os.Setenv(EnvKeyPath, currentHost+EnvValPath)
}

// socketType used by gRPC listener
type socketType string

const (
	// sockUnix defines that gRPC server is listening to UNIX socket
	sockUnix socketType = "unix"
	// sockTCP defines that gRPC server is listening to TCP socket
	sockTCP socketType = "tcp"
)

func initializeStaticConfig(machineID uuid.UUID) config.StaticConfigManager {
	staticCfgManager := config.NewFilesystemStaticConfigManager()
	if err := staticCfgManager.SetRolloutGroup(remote.GenerateRolloutGroup(machineID)); err != nil {
		if !errors.Is(err, config.ErrStaticValueAlreadySet) {
			log.Error("failed to configure rollout group:", err)
		}
	}
	return staticCfgManager
}

func main() {
	appStartTime := time.Now()
	ksMode := flag.Bool("killswitch-mode", false, "sets killswitch rules and stops")
	flag.Parse()
	if *ksMode {
		log.Info("Daemon running in killswitch mode")
	}
	stopLevelWatcher := log.SetupLogger(logWriter(), internal.LogLevelFile, log.DefaultLevel())
	defer stopLevelWatcher()

	// pprof
	if internal.IsDevEnv(Environment) {
		go func() {
			// #nosec G114 -- not used in production
			if err := http.ListenAndServe(fmt.Sprintf(":%d", Port), nil); err != nil {
				log.Error(err)
			}
		}()
	}

	log.Info("Daemon has started")

	if err := SetBufferSizeForHTTP3(); err != nil {
		log.Warn("failed to set buffer size for HTTP/3:", err)
	}

	machineIdGenerator := config.NewMachineID(os.ReadFile, os.Hostname)

	// Config
	configEvents := daemonevents.NewConfigEvents()
	fsystem := config.NewFilesystemConfigManager(
		config.SettingsDataFilePath,
		config.InstallFilePath,
		Salt,
		machineIdGenerator,
		internal.StdFilesystemHandle{},
		configEvents.Config,
	)

	// Migrate allowlist configuration.
	// Must run before any other save call, otherwise the old key is written back.
	if err := fsystem.SaveWith(daemon.MigrateLegacyAllowlist); err != nil {
		log.Error("failed to migrate legacy config:", err)
	}

	// Migrate the application settings
	if err := fsystem.SaveWith(daemon.MigrateConfig); err != nil {
		log.Error("failed to cleanup config:", err)
	}

	var cfg config.Config
	if err := fsystem.Load(&cfg); err != nil {
		log.Error(err)
		if err := fsystem.Reset(false, false); err != nil {
			log.Fatal(err)
		}
	}

	if err := daemon.MigrateDeprecatedGroupsAutoconnect(fsystem); err != nil {
		log.Warn("failed to migrate deprecated autoconnect groups:", err)
	}

	// Events

	daemonEvents := daemonevents.NewEventsEmpty()
	meshnetEvents := meshnet.NewEventsEmpty()
	debugSubject := &subs.Subject[string]{}
	infoSubject := &subs.Subject[string]{}
	errSubject := &subs.Subject[error]{}
	heartBeatSubject := &subs.Subject[time.Duration]{}
	httpCallsSubject := &subs.Subject[events.DataRequestAPI]{}

	loggerSubscriber := logger.Subscriber{}
	if internal.Environment(Environment) == internal.Development {
		debugSubject.Subscribe(loggerSubscriber.NotifyMessage)
	}
	apiLogFn := loggerSubscriber.NotifyRequestAPI
	if internal.IsDevEnv(Environment) {
		apiLogFn = loggerSubscriber.NotifyRequestAPIVerbose
	}

	httpCallsSubject.Subscribe(apiLogFn)
	infoSubject.Subscribe(loggerSubscriber.NotifyInfo)
	errSubject.Subscribe(loggerSubscriber.NotifyError)

	daemonEvents.Settings.Subscribe(logger.NewSubscriber())

	// try to restore resolv.conf if target file contains Nordvpn changes
	dns.RestoreDNS()

	// Firewall
	fw := firewall.NewFirewall(
		nft.NewNft(cfg.FirewallMark),
		cfg.Firewall,
		Environment,
		daemonEvents.Debugger.DebuggerEvents,
	)
	if *ksMode {
		if cfg.KillSwitch {
			log.Info("Enabling killswitch")
			err := fw.Configure(firewall.NewConfig(
				firewall.WithKillSwitch(true)))
			if err != nil {
				log.Debug(err)
			}
			out, err := exec.Command("nft", "list", "ruleset").CombinedOutput()
			if err != nil {
				log.Debug(err)
			}
			log.Debug("nft: ", string(out))
		}
		log.Info("Killswitch mode daemon stopping, waiting for internet")
		return
	}

	// API
	var err error
	var validator response.Validator
	if !internal.IsProdEnv(Environment) && os.Getenv(EnvIgnoreHeaderValidation) == "1" {
		validator = response.NoopValidator{}
	} else {
		validator, err = response.NewNordValidator()
		if err != nil {
			log.Fatal("Error on creating validator:", err)
		}
	}

	hostInfo := sysinfo.NewHostInfo()

	identity := request.NewClientIdentity(Version, features.BuildType, hostInfo)
	userAgent := identity.UserAgent()

	httpGlobalCtx, httpCancel := context.WithCancel(context.Background())

	// simple standard http client with dialer wrapped inside
	simpleTransportNeedsRecreate := true
	httpClientSimple := request.NewStdHTTP()
	h1SimpleTransport := request.NewHTTPReTransport(
		1, 1, "HTTP/1.1", createSimpleH1Transport(Environment), nil, simpleTransportNeedsRecreate)
	daemonEvents.Service.Connect.Subscribe(h1SimpleTransport.NotifyConnect)

	nordAgent := identity.NordAgent()
	log.Info(request.NordAgentHeader+":", nordAgent)

	httpClientSimple.Transport = request.NewNordAgentRoundTripper(
		request.NewPublishingRoundTripper(
			request.NewContextRoundTripper(h1SimpleTransport, httpGlobalCtx),
			httpCallsSubject,
		),
		nordAgent,
	)

	cdnUrl := core.CDNURL
	if !internal.IsProdEnv(Environment) && os.Getenv(EnvNordCdnUrl) != "" {
		cdnUrl = os.Getenv(EnvNordCdnUrl)
	}
	log.Info("CDN URL:", cdnUrl)

	realTimeProtectionServers, resolver := buildRTPServersAndResolver(
		userAgent,
		cdnUrl,
		httpClientSimple,
		validator,
		cfg.FirewallMark,
		network.ExponentialBackoff,
		daemonEvents.Service,
	)

	httpClientWithRotator := request.NewStdHTTP()
	httpClientWithRotator.Transport = request.NewNordAgentRoundTripper(
		createTimedOutTransport(
			resolver,
			cfg.FirewallMark,
			httpCallsSubject,
			daemonEvents.Service.Connect,
			httpGlobalCtx,
			Environment,
		),
		nordAgent,
	)

	cdnAPI := core.NewCDNAPI(
		userAgent,
		cdnUrl,
		httpClientWithRotator,
		validator,
	)

	// Detect package type at startup
	detectedPackageType := internal.DetectPackageType()
	log.Infof("Detected package type: %s\n", detectedPackageType)

	repoAPI := daemon.NewRepoAPI(
		userAgent,
		daemon.RepoURL,
		Version,
		internal.Environment(Environment),
		detectedPackageType,
		Arch,
		DebArch,
		RpmArch,
		httpClientSimple,
	)
	gwret := netlinkrouter.Retriever{}

	dnsSetter := dns.NewDNSServiceSetter(daemonEvents.Debugger.DebuggerEvents)
	dnsHostSetter := dns.NewHostsFileSetter(dns.HostsFilePath)

	eventsDbPath := filepath.Join(internal.DatFilesPathCommon, "moose.db")
	if err := assignMooseDBPermissions(eventsDbPath); err != nil {
		log.Fatal(err)
	}

	machineID := machineIdGenerator.GetMachineID()
	staticCfg := initializeStaticConfig(machineID)

	// obfuscated machineID and add the mask to identify how the ID was generated
	deviceID := fmt.Sprintf(
		"%x_%d",
		sha256.Sum256([]byte(machineID.String()+Salt)),
		machineIdGenerator.GetUsedInformationMask(),
	)

	// Build client API and session stores
	clientAPI, sessionBuilder := buildClientAPIAndSessionStores(
		userAgent,
		httpClientWithRotator,
		validator,
		fsystem,
	)

	// populate build target configuration
	buildTarget := config.BuildTarget{
		Version:      Version,
		Environment:  Environment,
		Architecture: Arch,
	}
	if hostInfo.Architecture != "" {
		if archVariant, err := machineIdGenerator.GetArchitectureVariantName(hostInfo.Architecture); err == nil {
			buildTarget.Architecture = archVariant
		}
	}

	dataUpdateEvents := daemonevents.NewDataUpdateEvents()
	dm := daemon.NewDataManager(
		daemon.InsightsFilePath,
		daemon.ServersDataFilePath,
		daemon.CountryDataFilePath,
		daemon.VersionFilePath,
		dataUpdateEvents,
	)

	analytics := newAnalytics(
		eventsDbPath,
		fsystem,
		clientAPI,
		httpClientSimple,
		buildTarget,
		hostInfo,
		deviceID,
		dm,
	)

	heartBeatSubject.Subscribe(analytics.NotifyHeartBeat)
	httpCallsSubject.Subscribe(analytics.NotifyRequestAPI)
	configEvents.Subscribe(analytics)
	daemonEvents.Subscribe(analytics)

	firstopen.RegisterNotifier(
		fsystem,
		daemonEvents.Service.FirstTimeOpened,
		analytics.OnFirstOpen,
	)

	daemonEvents.Service.Connect.Subscribe(loggerSubscriber.NotifyConnect)
	daemonEvents.Settings.Publish(cfg)

	rolloutGroup, err := staticCfg.GetRolloutGroup()
	if err != nil {
		log.Error("getting rollout group:", err)
		// in case of error, rollout group is `0`
	}
	rcConfig := getRemoteConfigGetter(
		buildTarget,
		RemotePath,
		cdnAPI,
		remote.NewRemoteConfigAnalytics(
			daemonEvents.Debugger.DebuggerEvents,
			rolloutGroup,
		),
		rolloutGroup,
	)

	// try to load config from disk if it was previously downloaded
	rcConfig.TryPreload()

	vpnLibtelioConfigGetter := vpnLibtelioConfigGetterImplementation(fsystem, rcConfig)
	vpnNordWhisperConfigGetter := vpnNordWhisperConfigGetterImplementation(fsystem, rcConfig)

	internalVpnEvents := vpn.NewInternalVPNEvents()

	// Networker
	vpnFactory := getVpnFactory(
		eventsDbPath,
		cfg.FirewallMark,
		internal.IsDevEnv(Environment),
		vpnLibtelioConfigGetter,
		vpnNordWhisperConfigGetter,
		Version,
		internalVpnEvents,
		rcConfig.IsFeatureEnabled(remote.FeatureENS),
	)

	vpn, err := vpnFactory(cfg.VPNProtocol)
	if err != nil {
		// if NordWhisper was disabled we'll fall back automatically to NordLynx if autoconnect is enabled or tell user
		// to switch to a different protocol
		if !errors.Is(err, ErrNordWhisperDisabled) {
			log.Fatal(err)
		} else {
			log.Error("failed to build NordWhisper VPN, it was disabled during compilation")
		}
	}

	mesh, err := meshnetImplementation(vpnFactory)
	if err != nil {
		log.Fatal(err)
	}

	allowlistRouter := routes.NewRouter(
		&norouter.Facade{},
		&netlinkrouter.Router{},
		cfg.Routing.Get(),
	)
	vpnRouter := routes.NewRouter(
		&norouter.Facade{},
		&netlinkrouter.Router{},
		cfg.Routing.Get(),
	)
	meshRouter := routes.NewRouter(
		&norouter.Facade{},
		&netlinkrouter.Router{},
		cfg.Routing.Get(),
	)

	connectionInfo := state.NewConnectionInfo()
	statePublisher := state.NewState()
	internalVpnEvents.Subscribe(connectionInfo)
	connectionInfo.SubscribeToInternalStateChanges(statePublisher)
	connectionInfo.SubscribeToPauseCancelled(analytics)
	daemonEvents.Service.Connect.Subscribe(connectionInfo.ConnectionStatusNotifyConnect)
	daemonEvents.Service.Connect.Subscribe(
		openvpn.NewDCOAnalytics(daemonEvents.Debugger.DebuggerEvents).NotifyConnect)
	daemonEvents.Service.Disconnect.Subscribe(connectionInfo.ConnectionStatusNotifyDisconnect)
	daemonEvents.User.Subscribe(statePublisher)
	configEvents.Subscribe(statePublisher)

	netw := networker.NewCombined(
		vpn,
		mesh,
		gwret,
		infoSubject,
		allowlistRouter,
		dnsSetter,
		fw,
		device.DefaultRouteIfNames,
		routes.NewPolicyRouter(
			&norule.Facade{},
			iprule.NewRouter(
				routes.NewSysctlRPFilterManager(),
				ifgroup.NewNetlinkManager(device.DefaultRouteInterfaces),
				cfg.FirewallMark,
			),
			cfg.Routing.Get(),
		),
		dnsHostSetter,
		vpnRouter,
		meshRouter,
		cfg.FirewallMark,
		cfg.LanDiscovery,
		ipv6.NewIpv6(),
		cfg.ARPIgnore.Get(),
		kernel.NewSysctlSetter(
			networker.ArpIgnoreParamName, 1,
		),
		cfg.AutoConnectData.Allowlist,
		kernel.NewSysctlSetter(
			networker.IpForwardParamName, 1,
		),
	)

	keygen, err := keygenImplementation(vpnFactory)
	if err != nil {
		log.Fatal(err)
	}

	var norduserService norduserservice.Service
	if snapconf.IsUnderSnap() {
		norduserService = norduserservice.NewNorduserSnapService()
	} else {
		norduserService = norduserservice.NewChildProcessNorduser()
	}

	norduserClient := norduserservice.NewNorduserGRPCClient()

	meshRegistry := registry.NewNotifyingRegistry(clientAPI, meshnetEvents.PeerUpdate)
	deviceKeyManager := devicekey.NewDeviceKeyManager(
		fsystem,
		keygen,
		meshRegistry,
		clientAPI,
		hostInfo,
	)

	meshMapper := mapper.NewNotifyingMapper(
		mapper.NewCachingMapper(clientAPI, time.Minute*5),
		meshnetEvents.SelfRemoved,
		meshnetEvents.PeerUpdate,
	)

	meshnetEvents.PeerUpdate.Subscribe(refresher.NewMeshnet(
		meshMapper, deviceKeyManager, fsystem, netw,
	).NotifyPeerUpdate)

	meshUnsetter := meshunsetter.NewMeshnet(
		fsystem,
		netw,
		errSubject,
		norduserClient,
	)
	meshnetEvents.SelfRemoved.Subscribe(meshUnsetter.NotifyDisabled)

	accountUpdateEvents := daemonevents.NewAccountUpdateEvents()
	accountUpdateEvents.Subscribe(statePublisher)

	servicesState := auth.NewServicesState(clientAPI, deviceKeyManager)
	userServicesEvents := daemonevents.NewUserServicesEvents()
	userServicesEvents.Subscribe(servicesState)
	daemonEvents.User.Logout.Subscribe(servicesState.NotifyLogout)

	// Create auth checker with all session stores
	authChecker := auth.NewRenewingChecker(
		fsystem,
		clientAPI,
		daemonEvents.User.MFA,
		daemonEvents.User.Logout,
		errSubject,
		accountUpdateEvents,
		servicesState,
		sessionBuilder.GetStores()...,
	)

	dedicatedServerStateEvents := daemonevents.NewDedicatedServerStateEvents()
	dedicatedServerStatePublisher := daemon.NewDedicatedServerState(daemonEvents.Service.DedicatedServerStatus,
		clientAPI)
	dedicatedServerStateEvents.Subscribe(dedicatedServerStatePublisher)

	notificationClient := nc.NewClient(
		nc.MqttClientBuilder{},
		infoSubject,
		errSubject,
		meshnetEvents.PeerUpdate,
		userServicesEvents.ServicesUpdate,
		dedicatedServerStateEvents.DedicatedServerStateUpdate,
		nc.NewCredsFetcher(clientAPI, fsystem),
		cfg.FirewallMark,
		resolver,
	)

	// on session unrecoverable error perform user log-out action
	logoutHandler := daemon.NewLogoutHandler(daemon.LogoutHandlerDependencies{
		AuthChecker:            authChecker,
		Networker:              netw,
		NotificationClient:     notificationClient,
		ConfigManager:          fsystem,
		PublishLogoutEventFunc: daemonEvents.User.Logout.Publish,
		PublishDisconnectFunc:  daemonEvents.Service.Disconnect.Publish,
		DebugPublisherFunc:     debugSubject.Publish,
		DeviceKeyInvalidator:   deviceKeyManager,
	})

	// Configure error handlers for all session stores
	sessionBuilder.ConfigureErrorHandlers(logoutHandler)

	dataUpdateEvents.Subscribe(statePublisher)
	daemonEvents.User.Logout.Subscribe(dm.NotifyLogout)

	pauseEvents := daemonevents.NewPauseEvents()
	pauseEvents.Subscribe(statePublisher)

	consentChecker := newConsentChecker(
		internal.IsDevEnv(Environment),
		fsystem,
		clientAPI,
		authChecker,
		analytics,
		deviceKeyManager,
	)
	consentChecker.PrepareDaemonIfConsentNotCompleted()

	sharedContext := sharedctx.New()
	recentConnections := recents.NewRecentConnectionsStore(
		internal.RecentVPNConnectionsFilename,
		&internal.StdFilesystemHandle{},
		func() {
			dataUpdateEvents.RecentsUpdate.Publish(events.DataRecentsChanged{})
		},
	)
	if err = recentConnections.MigrateDeprecatedP2PGroup(); err != nil {
		log.Error("failed to migrate deprecated P2P group from recent connections:", err)
	}

	rpc := daemon.NewRPC(
		internal.Environment(Environment),
		authChecker,
		fsystem,
		dm,
		clientAPI,
		clientAPI,
		clientAPI,
		clientAPI,
		clientAPI,
		cdnAPI,
		repoAPI,
		core.NewOAuth2(httpClientWithRotator, daemon.BaseURL, validator),
		Version,
		daemonEvents,
		vpnFactory,
		netw,
		debugSubject,
		realTimeProtectionServers,
		notificationClient,
		analytics,
		norduserService,
		statePublisher,
		sharedContext,
		rcConfig,
		connectionInfo,
		consentChecker,
		recentConnections,
		dataUpdateEvents,
		pauseEvents,
		deviceKeyManager,
	)

	ensMonitor := ens.NewMonitor(
		netw,
		rcConfig,
		rpc.ReconnectOnServerMaintenanceEvent,
		daemonEvents.Debugger.DebuggerEvents,
	)
	internalVpnEvents.ConnectionError.Subscribe(ensMonitor.HandleENSNotification)
	ensMonitor.Start()

	meshService := meshnet.NewServer(
		authChecker,
		fsystem,
		deviceKeyManager,
		inviter.NewNotifyingInviter(clientAPI, meshnetEvents.PeerUpdate),
		netw,
		meshRegistry,
		meshMapper,
		realTimeProtectionServers,
		errSubject,
		daemonEvents,
		norduserClient,
		sharedContext,
	)
	rcConfig.Subscribe(meshService)

	opts := []grpc.ServerOption{
		grpc.Creds(internal.NewUnixSocketCredentials(internal.NewDaemonAuthenticator())),
	}

	norduserMonitor := norduser.NewNorduserProcessMonitor(norduserService)
	norduserMonitorCtx, norduserMonitorCancelFunc := context.WithCancel(context.Background())
	go func() {
		if snapconf.IsUnderSnap() {
			if err := norduserMonitor.StartSnap(); err != nil {
				log.Error("Error when starting norduser monitor for snap:", err.Error())
			}
		} else {
			if err := norduserMonitor.Start(norduserMonitorCtx); err != nil {
				log.Error("Error when starting norduser monitor:", err.Error())
			}
		}
	}()

	middleware := grpcmiddleware.Middleware{}
	if snapconf.IsUnderSnap() {
		checker := snapconf.NewSnapChecker(errSubject)
		middleware.AddStreamMiddleware(checker.StreamInterceptor)
		middleware.AddUnaryMiddleware(checker.UnaryInterceptor)
	} else {
		// in non snap environment, norduser is started on the daemon side on every command
		norduserMiddleware := norduser.NewStartNorduserMiddleware(norduserService)
		middleware.AddStreamMiddleware(norduserMiddleware.StreamMiddleware)
		middleware.AddUnaryMiddleware(norduserMiddleware.UnaryMiddleware)
	}

	opts = append(opts, grpc.StreamInterceptor(middleware.StreamIntercept))
	opts = append(opts, grpc.UnaryInterceptor(middleware.UnaryIntercept))
	s := grpc.NewServer(opts...)

	pb.RegisterDaemonServer(s, rpc)
	meshpb.RegisterMeshnetServer(s, meshService)

	// initialize and register telemetry service with grpc server
	telemetryService := telemetry.New(analytics.OnTelemetry)
	telemetrypb.RegisterTelemetryServiceServer(s, telemetryService)

	// Start jobs
	go func() {
		var (
			listener net.Listener
			err      error
		)
		switch socketType(ConnType) {
		case sockUnix:
			// use systemd listener by default
			listenerFunction := internal.SystemDListener
			// switch to manual if pids mismatch
			if os.Getenv(internal.ListenPID) != strconv.Itoa(os.Getpid()) {
				listenerFunction = internal.ManualListenerIfNotInUse(ConnURL,
					internal.PermUserRWGroupRW, internal.DaemonPid)
			}
			listener, err = listenerFunction()
			if err != nil {
				log.Fatalf("Error on listening to UNIX domain socket: %s\n", err)
			}
			if snapconf.IsUnderSnap() {
				internal.UpdateFilePermissions(
					ConnURL,
					internal.PermUserRWGroupRWOthersRW,
				)
			}
			// limit count of requests on socket at the same time from
			// non-authorized users to prevent from crashing daemon
			listener = netutil.LimitListener(listener, 100)
		case sockTCP:
			listener, err = net.Listen("tcp", ConnURL)
			if err != nil {
				log.Fatalf("Error on listening to TCP %s: %s\n", ConnURL, err)
			}
		default:
			log.Fatalf("Invalid predefined connection type: %s", ConnType)
		}

		appStartDuration := time.Since(appStartTime).Milliseconds()
		if err := analytics.NotifyAppStartTime(appStartDuration); err != nil {
			log.Error("setting app start time:", err)
		}

		if err := s.Serve(listener); err != nil {
			log.Fatal(err)
		}
	}()

	go func() {
		if err := dm.LoadData(); err != nil {
			log.Warn("DataManager failed to load data:", err)
		}
		log.Info("data successfully loaded from disk")
		if err := daemon.MigrateAutoconnectTarget(fsystem, dm); err != nil {
			log.Warn("failed to migrate autoconnect target:", err)
		}
	}()

	purchasesSubject := &subs.Subject[[]core.Purchase]{}
	purchasesSubject.Subscribe(analytics.NotifyPurchases)

	rpc.StartKillSwitch()
	rpc.StartJobs(statePublisher, heartBeatSubject, purchasesSubject)
	rpc.StartRemoteConfigLoaderJob(rcConfig)
	meshService.StartJobs()
	if internal.IsSystemd() {
		go rpc.StartSystemShutdownMonitor()
	}

	if cfg.AutoConnect {
		go rpc.StartAutoConnect(network.ExponentialBackoff)
	}
	monitor, err := netstate.NewNetlinkMonitor([]string{
		openvpn.InterfaceName,
		nordlynx.InterfaceName,
		internal.NordWhisperInterfaceName,
	})
	if err != nil {
		log.Fatal(err)
	}
	monitor.Start(netw)

	if ok, _ := authChecker.IsLoggedIn(); ok {
		go daemon.StartNC(notificationClient)
		if err := rpc.RegisterDedicatedServers(); err != nil {
			log.Warn("failed to sync device:", err)
		}
	}
	if cfg.Mesh {
		go rpc.StartAutoMeshnet(meshService, network.ExponentialBackoff)
	}

	// Graceful stop

	signals := internal.GetSignalChan()
	sig := <-signals
	log.Info("Received signal:", sig)
	ensMonitor.Stop()
	s.Stop()
	norduserMonitorCancelFunc()
	norduserService.StopAll()

	httpCancel()

	if err := notificationClient.Stop(); err != nil {
		log.Error("stopping NC:", err)
	}
	if _, err := rpc.DoDisconnect(); err != nil {
		log.Error("disconnecting from VPN:", err)
	}
	if err := netw.UnSetMesh(); err != nil && !errors.Is(err, networker.ErrMeshNotActive) {
		log.Error("disconnecting from meshnet:", err)
	}
	if sig != unix.SIGUSR1 {
		if err := rpc.StopKillSwitch(); err != nil {
			log.Error("stopping KillSwitch:", err)
		}
	}
	if err := analytics.Stop(); err != nil {
		log.Error("stopping analytics:", err)
	}
	log.Info("Daemon stopped")
}

func logWriter() io.Writer {
	if !snapconf.IsUnderSnap() {
		return os.Stdout
	}
	return io.MultiWriter(os.Stdout, internal.FileLogOutput(
		snapconf.DaemonLogPath(),
		internal.MaxUserLogSizeMB,
	))
}

// assignMooseDBPermissions updates moose DB permissions.
// If the file doesn't exist it will be created withe the desired permissions.
func assignMooseDBPermissions(eventsDbPath string) error {
	const permissions os.FileMode = internal.PermUserRWGroupRW

	if !internal.FileExists(eventsDbPath) {
		_, err := internal.FileCreate(eventsDbPath, permissions)
		return err
	}
	// Change permission of the existing DB, because older versions had read for everyone
	if err := os.Chmod(eventsDbPath, permissions); err != nil {
		log.Error(err)
	}

	if gid, err := internal.GetNordvpnGid(); err == nil {
		if err := os.Chown(eventsDbPath, os.Getuid(), gid); err != nil {
			log.Error(err)
		}
	} else {
		log.Error(err)
	}
	return nil
}

// buildClientAPIAndSessionStores creates and configures the client API and session stores
func buildClientAPIAndSessionStores(
	userAgent string,
	httpClient *http.Client,
	validator response.Validator,
	fsystem config.Manager,
) (core.ClientAPI, *SessionStoresBuilder) {
	simpleAPI := core.NewSimpleAPI(
		userAgent,
		daemon.BaseURL,
		httpClient,
		validator,
	)

	builder := NewSessionStoresBuilder(fsystem)
	smartAPI := core.NewSmartClientAPI(simpleAPI, builder.BuildAccessTokenStore(simpleAPI))

	builder.BuildVPNCredsStore(smartAPI)
	builder.BuildTrustedPassStore(smartAPI)
	builder.BuildNCCredsStore(smartAPI)

	return smartAPI, builder
}

func buildRTPServersAndResolver(
	userAgent string,
	cdnUrl string,
	httpClientSimple *http.Client,
	validator response.Validator,
	fwmark uint32,
	timeoutFn dns.CalculateRetryDelayForAttempt,
	serviceEvents *daemonevents.ServiceEvents,
) (*dns.NameServers, network.DNSResolver) {
	cdn := core.NewCDNAPI(userAgent, cdnUrl, httpClientSimple, validator)
	protectionServers := dns.NewNameServers()
	// fetch async the real time protection servers, because FetchProtectionServers will retry until is successful
	go protectionServers.FetchRTPServers(cdn.FetchRealTimeProtection, timeoutFn)

	resolver := network.NewResolver(protectionServers, fwmark, serviceEvents)
	return protectionServers, resolver
}
