package cli

import (
	"context"
	"errors"
	"net/url"

	"github.com/NordSecurity/nordvpn-linux/client"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"

	"github.com/fatih/color"
	"github.com/urfave/cli/v2"
)

// Login descriptions
const (
	LoginUsageText          = "Logs you in"
	LoginDescription        = "Log in to NordVPN by using the default method. We'll take you to your browser for login and then bring you back to the app. Other login methods are available as options."
	LoginFlagTokenUsageText = "Log in to NordVPN by using a token generated in your Nord Account. This login option doesn't support multi-factor authentication. Tokens are revoked at logout. Use \"nordvpn logout --help\" for more info." // #nosec
	LoginCallbackUsageText  = "Complete the login manually if your browser fails to open the app. After you successfully log in on your browser, copy the link of the \"Continue\" button and paste it enclosed in quotation marks as an argument for this option."
)

func (c *cmd) Login(ctx *cli.Context) error {
	resp, err := c.client.IsLoggedIn(context.Background(), &pb.Empty{})
	if err != nil {
		return formatError(err)
	}

	if resp.GetIsLoggedIn() {
		return formatError(internal.ErrAlreadyLoggedIn)
	}

	if resp.Status == pb.LoginStatus_CONSENT_MISSING {
		// ask user for consent
		if err := c.triggerSetAnalyticsFlow(MsgConsentAgreementLoginTitle); err != nil {
			return formatError(err)
		}
	}

	// continue with login
	return c.loginCmd(ctx)
}

func (c *cmd) loginCmd(ctx *cli.Context) error {
	loginCallback := ctx.Bool(flagLoginCallback)
	if loginCallback {
		return c.oauth2(ctx, true)
	}
	token := ctx.Bool(flagToken)
	if token {
		err := c.loginWithToken(ctx)
		if err != nil {
			return formatError(err)
		}

		return nil
	}

	return c.login(pb.LoginType_LoginType_LOGIN)
}

func (c *cmd) login(requestType pb.LoginType) error {
	// #nosec G104 -- fire-and-forget analytics
	c.client.ReportUIEvent(context.Background(), &pb.UIEvent{
		FormReference: pb.UIEvent_CLI,
		ItemName:      pb.UIEvent_LOGIN,
		ItemType:      pb.UIEvent_CLICK,
	})

	resp, err := c.client.LoginOAuth2(
		context.Background(),
		&pb.LoginOAuth2Request{
			Type: requestType,
		},
	)
	if err != nil {
		return formatError(err)
	}

	switch resp.Status {
	case pb.LoginStatus_UNKNOWN_OAUTH2_ERROR:
		return formatError(internal.ErrUnhandled)
	case pb.LoginStatus_NO_NET:
		return formatError(internal.ErrNoNetWhenLoggingIn)
	case pb.LoginStatus_ALREADY_LOGGED_IN:
		return formatError(internal.ErrAlreadyLoggedIn)
	case pb.LoginStatus_CONSENT_MISSING:
		if err := c.triggerSetAnalyticsFlow(MsgConsentAgreementLoginTitle); err != nil {
			return formatError(err)
		}
		// restart login flow after consent was completed
		return c.login(requestType)
	case pb.LoginStatus_SUCCESS:
		if url := resp.Url; url != "" {
			color.Green("Continue in the browser: %s", url)
		} else {
			return formatError(internal.ErrUnhandled)
		}
	}

	return nil
}

func (c *cmd) loginWithToken(ctx *cli.Context) error {
	// check if token was provided as CLI argument
	rawToken := ctx.Args().First()

	var token string
	var err error

	if rawToken != "" {
		// token provided as an argument (backwards compatibility)
		token, err = validateToken(rawToken)
	} else {
		// use interactive secure prompt
		token, err = readTokenFromTerminal()
	}

	if err != nil {
		switch {
		case errors.Is(err, ErrStdinNotTerminal):
			return formatError(errors.New(client.TokenInputNotTerminal))
		case errors.Is(err, ErrTokenEmpty):
			return formatError(errors.New(client.TokenLoginFailure))
		case errors.Is(err, ErrTokenTooLong):
			return formatError(errors.New(client.TokenInvalid))
		default:
			return formatError(err)
		}
	}

	// #nosec G104 -- fire-and-forget analytics
	c.client.ReportUIEvent(context.Background(), &pb.UIEvent{
		FormReference: pb.UIEvent_CLI,
		ItemName:      pb.UIEvent_LOGIN_TOKEN,
		ItemType:      pb.UIEvent_CLICK,
	})

	resp, err := c.client.LoginWithToken(context.Background(), &pb.LoginWithTokenRequest{
		Token: token,
	})
	if err != nil {
		return formatError(err)
	}
	return LoginRespHandler(ctx, resp)
}

func LoginRespHandler(ctx *cli.Context, resp *pb.LoginResponse) error {
	switch resp.Type {
	case internal.CodeGatewayError:
		return formatError(errors.New(client.ConnectTimeoutError))
	case internal.CodeUnauthorized:
		return formatError(errors.New(client.LegacyLoginFailure))
	case internal.CodeBadRequest:
		return formatError(errors.New(client.LoginFailure))
	case internal.CodeTokenLoginFailure:
		return formatError(errors.New(client.TokenLoginFailure))
	case internal.CodeTokenInvalid:
		return formatError(errors.New(client.TokenInvalid))
	case internal.CodeSuccess:
		color.Green(LoginSuccess, ctx.App.Name)
		color.Yellow("\nNOTE: %s", MsgNordVPNGroup)
	}
	return nil
}

// oauth2 is called by the browser during login via OAuth2.
func (c *cmd) oauth2(ctx *cli.Context, regularLogin bool) error {
	if ctx.NArg() != 1 {
		return formatError(errors.New("expected a url"))
	}

	url, err := url.Parse(ctx.Args().First())
	if err != nil {
		return formatError(err)
	}

	if url.Scheme != "nordvpn" {
		return formatError(errors.New("expected a url with nordvpn scheme"))
	}

	loginType := pb.LoginType_LoginType_LOGIN
	if !regularLogin {
		loginType = pb.LoginType_LoginType_SIGNUP
	}

	_, err = c.client.LoginOAuth2Callback(context.Background(), &pb.LoginOAuth2CallbackRequest{
		Token: url.Query().Get("exchange_token"),
		Type:  loginType,
	})
	if err != nil {
		return formatError(err)
	}

	color.Green(LoginSuccess, ctx.App.Name)
	color.Yellow("\nNOTE: %s", MsgNordVPNGroup)
	return nil
}
