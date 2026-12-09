import pytest

import lib
from lib import (
    daemon,
    info,
    logging,
    login,
    selenium,
    CliToggle
)
from lib.shell import sh_no_tty


def setup_function(function):  # noqa: ARG001
    daemon.start()

    logging.log()


def teardown_function(function):  # noqa: ARG001
    logging.log(data=info.collect())
    logging.log()

    sh_no_tty.nordvpn.set.defaults("--logout", "--off-killswitch")
    daemon.stop()


@pytest.mark.skip("Does not work on Docker")
def test_selenium_login():
    """Manual TC: LVPN-497"""

    preferences = [
        ["network.protocol-handler.expose.nordvpn", True],
        ["network.protocol-handler.external.nordvpn", True],
        ["network.protocol-handler.app.nordvpn", "/usr/bin/nordvpn"]
        ]

    sel = selenium.SeleniumBrowser(preferences)
    browser = sel.browser_get()

    with lib.Defer(sel.browser_kill):
        # Get login link from NordVPN app, trim all spaces & chars after link itself
        login_link = sh_no_tty.nordvpn.login(_tty_out=False).strip().split(": ")[1]
        print(f"Login link: {login_link}\n")

        # Open login link from NordVPN app
        browser.get(login_link)
        print(f"Browser URL: {browser.current_url}\n")

        try:
            credentials = login.get_credentials("default")
            # Username page
            sel.browser_element_interact(selenium.NA_USERNAME_PAGE_TEXTBOX_XPATH, credentials.email)
            sel.browser_element_interact(selenium.NA_USERNAME_PAGE_BUTTON_XPATH)

            # Password page
            sel.browser_element_interact(selenium.NA_PASSWORD_PAGE_TEXTBOX_XPATH, credentials.password)
            sel.browser_element_interact(selenium.NA_PASSWORD_PAGE_BUTTON_XPATH)

            # Continue to app page
            sel.browser_element_interact(selenium.NA_CONTINUE_PAGE_LINK_BUTTON)
        except:  # noqa: E722
            browser.save_screenshot(selenium.BROWSER_LOGS_PATH + "Screenshot.png")
            pytest.fail()

        assert credentials.email in sh_no_tty.nordvpn.account()

        output = sh_no_tty.nordvpn.logout(_tty_out=False)
        print(f"Logout action output: {output}\n")
        assert selenium.LOGOUT_MSG_SUCCESS in output, "Logout should show success message"


def test_selenium_login_callback():
    """Manual TC: LVPN-717"""

    sel = selenium.SeleniumBrowser()
    browser = sel.browser_get()

    with lib.Defer(sel.browser_kill):
        sh_no_tty.nordvpn.set.analytics(CliToggle.ON)
        # Get login link from NordVPN app, trim all spaces & chars after link itself
        login_link = sh_no_tty.nordvpn.login(_tty_out=False).strip().split(": ")[1]
        print(f"Login link: {login_link}\n")

        # Open login link from NordVPN app
        browser.get(login_link)
        print(f"Browser URL: {browser.current_url}\n")

        try:
            credentials = login.get_credentials("default")
            # Username page
            sel.browser_element_interact(selenium.NA_USERNAME_PAGE_TEXTBOX_XPATH, credentials.email)
            sel.browser_element_interact(selenium.NA_USERNAME_PAGE_BUTTON_XPATH)

            # Password page
            sel.browser_element_interact(selenium.NA_PASSWORD_PAGE_TEXTBOX_XPATH, credentials.password)
            sel.browser_element_interact(selenium.NA_PASSWORD_PAGE_BUTTON_XPATH)

            # Continue to app page
            # preferences not set in constructor, so when we click link it does not redirect us to app.
            callback_link = sel.browser_element_interact(selenium.NA_CONTINUE_PAGE_LINK_BUTTON, return_attribute='href')
            print(f"Callback URL: {callback_link}\n")
        except:  # noqa: E722
            browser.save_screenshot(selenium.BROWSER_LOGS_PATH + "Screenshot.png")
            pytest.fail()

        output = sh_no_tty.nordvpn.login("--callback", callback_link, _tty_out=False)
        print(f"Callback login action output: {output}\n")
        assert selenium.LOGIN_MSG_SUCCESS in output, "Login via callback should show success message"
        assert credentials.email in sh_no_tty.nordvpn.account()
