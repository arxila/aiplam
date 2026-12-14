# =========================================================================
#
#   Copyright (c) 2026 Arxila OSS (https://arxila.io)
#
#   Licensed under the Apache License, Version 2.0 (the "License");
#   you may not use this file except in compliance with the License.
#   You may obtain a copy of the License at
#
#       http://www.apache.org/licenses/LICENSE-2.0
#
#   Unless required by applicable law or agreed to in writing, software
#   distributed under the License is distributed on an "AS IS" BASIS,
#   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
#   implied. See the License for the specific language governing
#   permissions and limitations under the License.
#
# =========================================================================
#
# Runs a command in a terminal (a pseudo-terminal), answers y when aiplam asks before changing links ("[y/N] "), and
# prints what the terminal showed, with plain line ends. For the cookbook's scripts (lib.sh, 'ask'): aiplam only asks
# in a terminal, and refuses without one unless given --yes, so its question can only be shown this way.
#
# Usage: python3 answer.py <command> [<argument>...]     (exits with the command's status)

import fcntl
import os
import pty
import struct
import sys
import termios


def main():
    pid, fd = pty.fork()
    if pid == 0:
        os.execvp(sys.argv[1], sys.argv[1:])
    # 40 rows and 120 columns, the width the pages are written for.
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 120, 0, 0))
    seen, answered = b"", False
    while True:
        try:
            data = os.read(fd, 4096)
        except OSError:  # the command ended and closed the terminal
            break
        if not data:
            break
        sys.stdout.buffer.write(data.replace(b"\r\n", b"\n"))
        sys.stdout.buffer.flush()
        seen += data
        if not answered and b"[y/N] " in seen:
            os.write(fd, b"y")
            answered = True
    _, status = os.waitpid(pid, 0)
    sys.exit(os.waitstatus_to_exitcode(status))


main()
