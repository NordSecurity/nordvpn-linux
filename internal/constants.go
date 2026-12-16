package internal

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
)

const (
	// ListenPID defines process id env key
	ListenPID = "LISTEN_PID"

	// ListenFDS defines systemDFile descriptors env key
	ListenFDS = "LISTEN_FDS"

	// ListenFDNames defines systemDFile descriptors names env key
	ListenFDNames = "LISTEN_FDNAMES"

	// Proto defines protocol to be used
	Proto = "unix"

	// TmpDir defines temporary storage directory
	TmpDir = "/tmp/"

	// NordvpnGroup that can access daemon socket
	NordvpnGroup = "nordvpn"

	// PermUserRWX user permission type to read write and execute
	PermUserRWX = 0o700

	// PermUserRW user permission type to read and write
	PermUserRW = 0o600

	// PermUserRWGroupRW permission type for user and group to read and write, everyone else - no access.
	PermUserRWGroupRW = 0o660

	// PermUserRWGroupROthersR user permission type for user to read and write to it, everyone else can only read it.
	PermUserRWGroupROthersR = 0o644

	// PermUserRWGroupRWOthersR allows user and group to read and write, other only read
	PermUserRWGroupRWOthersR = 0o664

	// PermUserRWGroupRWOthersRW user permission type for everyone to read and write to it.
	PermUserRWGroupRWOthersRW = 0o666

	// PermUserRWXGroupRXOthersRX forbidding group and others to write to it
	PermUserRWXGroupRXOthersRX = 0o755

	// ChattrExec is the chattr command executable name
	ChattrExec = "chattr"

	// LsattrExec is the lsattr command executable name
	LsattrExec = "lsattr"

	// SttyExec is a tool to change or print CLI settings
	SttyExec = "stty"

	// SystemctlExec defines system controller executable
	SystemctlExec = "systemctl"

	// NetworkctlExec defines network controller executable
	NetworkctlExec = "networkctl"

	// ServerDateFormat defines api date format
	ServerDateFormat = "2006-01-02 15:04:05"

	// Date format to include only the year and the month
	YearMonthDateFormat = "2006-01"

	// Fileshared defines filesharing process name
	Fileshare = "nordfileshare"

	Norduserd = "norduserd"

	NorduserdLogFileName = "norduserd" + LogFileExtension
	NordvpndLogFileName  = "nordvpnd" + LogFileExtension
	CLILogFileName       = "cli" + LogFileExtension
	MaxUserLogSizeMB     = 100

	// FileshareHistoryFile is the storage file used by libdrop
	FileshareHistoryFileName = "fileshare_history.db"

	FileshareSocket = TmpDir + "fileshare.sock"

	FileshareLogFileName = "nordfileshare" + LogFileExtension

	LogFileExtension = ".log"

	SecondsToWaitForIptablesLock = "5" // use string to easier concatenate into the command args

	// MFAEnabledStatusName is a string value used to denote enabled multifactor authentication in a response to the
	// /v1/users/oauth/mfa/status by the core API
	MFAEnabledStatusName = "enabled"
	// AllowlistMinPort defines min port which can be allowlisted
	AllowlistMinPort = 1
	// AllowlistMaxPort defines max port which can be allowlisted
	AllowlistMaxPort = 65535

	NordWhisperInterfaceName = "qtun"

	MaxBytesLimit             int64 = 1024*1024*20 + 1  // + 1 because we allow for values which are equal to the limit
	MaxDecompressedBytesLimit int64 = 1024*1024*100 + 1 // 100MB after decompression

	DebugEventMessageNamespace = "nordvpn-linux"

	FilesharePort = 49111

	// Subnets wider than this are considered as potentially unsafe to allowlist
	AllowlistTooWideSubnetPrefixThreshold = 8

	AppName = "NordVPN"

	// Pause intervals
	PauseSeconds5Min   uint32 = 5 * 60
	PauseSeconds15Min  uint32 = 15 * 60
	PauseSeconds30Min  uint32 = 30 * 60
	PauseSeconds1Hour  uint32 = 60 * 60
	PauseSeconds24Hour uint32 = 24 * 60 * 60
)

var (
	// RunDir defines default socket directory
	RunDir = PrefixCommonPath("/run/nordvpn")

	// LogPath defines where logs are located if systemd isn't used
	LogPath = PrefixDataPath("/var/log/nordvpn")

	// AppDataPath defines path where app data is stored
	AppDataPath = PrefixDataPath("/var/lib/nordvpn")

	// AppDataPathCommon defines path where common app data files are stored. These files may
	// be removed after every app update
	AppDataPathCommon = PrefixCommonPath("/var/lib/nordvpn")

	// AppDataPathStatic defines path where static app data (such as helper executables) are stored
	AppDataPathStatic = PrefixStaticPath("/usr/lib/nordvpn")

	DatFilesPath = filepath.Join(AppDataPath, "data")

	DatFilesPathCommon           = filepath.Join(AppDataPathCommon, "data")
	ConfigFilesPathCommon        = filepath.Join(AppDataPath, "conf")
	StaticConfigFilename         = filepath.Join(DatFilesPathCommon, "install_static.dat")
	RecentVPNConnectionsFilename = filepath.Join(DatFilesPathCommon, "recent_connections.dat")

	BakFilesPath = filepath.Join(AppDataPath, "backup")

	// OvpnTemplatePath defines filename of ovpn template file
	OvpnTemplatePath = filepath.Join(DatFilesPathCommon, "ovpn_template.xslt")

	// DaemonSocket defines system daemon socket file location
	DaemonSocket = filepath.Join(RunDir, "/nordvpnd.sock")

	// DaemonPid defines daemon PID file location
	DaemonPid = filepath.Join(RunDir, "/nordvpnd.pid")

	// LogLevelFile defines the path to the runtime log level control file
	LogLevelFile = filepath.Join(RunDir, "loglevel")

	// TelioLogLevelFile defines the path to telio log level control file
	TelioLogLevelFile = filepath.Join(RunDir, "teliologlevel")

	FileshareBinaryPath = filepath.Join(AppDataPathStatic, Fileshare)

	NorduserdBinaryPath = filepath.Join(AppDataPathStatic, Norduserd)

	// ReservedMeshnetSubnet are the IP addresses used for meshnet functionality. No peer can have this value
	ReservedMeshnetSubnet = netip.MustParsePrefix("100.64.0.0/29")

	// MeshSubnet is the subnet used for meshnet
	MeshSubnet = netip.MustParsePrefix("100.64.0.0/10")

	// DedicatedServerSubnet is the subnet used for Dedicated Server
	DedicatedServerSubnet = netip.MustParsePrefix("10.5.0.1/32")

	LocalNetworks = []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"169.254.0.0/16",
	}
	MulticastSubnet = "224.0.0.0/24"
	SSDPSubnet      = "239.255.255.250/32"
)

var (
	AccessTokenFormatValidatorFunc      = regexp.MustCompile(`^[a-f0-9]+$`).MatchString
	RenewalTokenFormatValidatorFunc     = regexp.MustCompile(`^[a-f0-9]+$`).MatchString
	TrustedPassTokenFormatValidatorFunc = regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString
)

func GetNorduserSocketSnap(uid uint32) string {
	return fmt.Sprintf("%s%d-%s.sock", TmpDir, uid, Norduserd)
}

// GetNorduserdSocket to communicate with norduser daemon
func GetNorduserdSocket(uid uint32) string {
	if uid == 0 {
		return fmt.Sprintf("/run/%s/%s.sock", Norduserd, Norduserd)
	}
	return fmt.Sprintf("/run/user/%d/%s/%s.sock", uid, Norduserd, Norduserd)
}

func GetNorduserSocketFork(uid uint32) string {
	return fmt.Sprintf("/tmp/%d-%s.sock", uid, Norduserd)
}

func getHomeDirPath() (string, error) {
	var homeDirectory string
	snapUserDataDir := os.Getenv("SNAP_USER_COMMON")
	if snapUserDataDir != "" {
		homeDirectory = snapUserDataDir
	} else {
		if dir, err := os.UserHomeDir(); err != nil {
			return "", errors.New("cannot get user home dir")
		} else {
			homeDirectory = dir
		}
	}

	_, err := os.Stat(homeDirectory)
	if homeDirectory == "" || os.IsNotExist(err) {
		return "", errors.New("user does not have a home directory")
	}

	return homeDirectory, nil
}

// GetConfigDirPath returns the directory used to store local user config
func GetConfigDirPath() (string, error) {
	homeDirectory, err := getHomeDirPath()
	if err != nil {
		return "", err
	}

	userConfigPath := filepath.Join(homeDirectory, ".config", "nordvpn")

	if err := EnsureDirFull(userConfigPath); err != nil {
		return "", fmt.Errorf("ensuring config dir: %w", err)
	}
	return userConfigPath, nil
}

// GetCacheDirPath returns the directory used to store local user logs
func GetCacheDirPath() (string, error) {
	homeDirectory, err := getHomeDirPath()
	if err != nil {
		return "", err
	}

	userCachePath := filepath.Join(homeDirectory, ".cache", "nordvpn")

	if err := EnsureDirFull(userCachePath); err != nil {
		return "", fmt.Errorf("ensuring cache dir: %w", err)
	}
	return userCachePath, nil
}

// GetNordvpnGid returns id of group defined in NordvpnGroup
func GetNordvpnGid() (int, error) {
	group, err := user.LookupGroup(NordvpnGroup)
	if err != nil {
		return 0, err
	}
	gid, err := strconv.ParseInt(group.Gid, 10, 32)
	if err != nil {
		return 0, err
	}
	return int(gid), nil
}
