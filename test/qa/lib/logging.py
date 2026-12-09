"""Logging utilities to make it easier to write to daemon logs."""
import datetime
import os
from pathlib import Path

# log file location
FILE = Path(os.environ["WORKDIR"]) / "dist" / "logs" / "daemon.log"


def log(data=None):
    """Log test name to the daemon logs or data if provided, but not both."""
    timestamp = datetime.datetime.now().strftime("%Y-%m-%d %H:%M:%S")

    if data:
        message = data
    else:
        message = os.environ["PYTEST_CURRENT_TEST"]
        print(message)

    FILE.parent.mkdir(parents=True, exist_ok=True)
    with FILE.open("a", encoding="utf-8") as f:
        f.write(f"{timestamp}:{message}\n")
