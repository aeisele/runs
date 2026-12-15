"""Exercise the CLI and real Tab completion in disposable Unix terminals."""

import errno
import os
from pathlib import Path
import pty
import select
import shutil
import signal
import sys
import tempfile
import time
from xml.sax.saxutils import quoteattr


def read_terminal(fd):
    try:
        return os.read(fd, 8192)
    except OSError as err:
        if err.errno == errno.EIO:  # Linux reports PTY hangup as EIO.
            return b""
        raise


def session(directory, command, steps, expected_status=0):
    pid, fd = pty.fork()
    if pid == 0:
        os.chdir(directory)
        os.environ.update(HOME=str(directory), HISTFILE="/dev/null", TERM="dumb")
        os.execvp(command[0], command)

    try:
        pending = b""
        for keys, expected in steps:
            if keys:
                os.write(fd, keys.encode())
            deadline = time.monotonic() + 15
            while expected.encode() not in pending:
                ready, _, _ = select.select([fd], [], [], max(0, deadline - time.monotonic()))
                if not ready:
                    raise AssertionError(f"{command}: expected {expected!r}, received {pending!r}")
                chunk = read_terminal(fd)
                if not chunk:
                    raise AssertionError(f"{command} exited early: {pending!r}")
                pending += chunk
            if expected:
                pending = pending.split(expected.encode(), 1)[1]
        # Drain the terminal until the child exits. Closing a PTY can
        # block on macOS while it still has output for the parent.
        while time.monotonic() < deadline:
            done, status = os.waitpid(pid, os.WNOHANG)
            if done:
                pid = None
                code = os.waitstatus_to_exitcode(status)
                assert code == expected_status, (command, code, pending)
                return
            if select.select([fd], [], [], 0.05)[0]:
                chunk = read_terminal(fd)
                if chunk:
                    pending += chunk
                else:
                    time.sleep(0.01)
        raise AssertionError(f"{command} did not exit: {pending!r}")
    finally:
        os.close(fd)
        if pid:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)


def test(root):
    configs = root / ".run"
    configs.mkdir()
    for i, name in enumerate(["My App", "Danger $(touch PWN) & 'two'!", "Bingo"]):
        (configs / f"Test {i}.run.xml").write_text(
            f'<configuration name={quoteattr(name)} type="Application">'
            '<option name="MAIN_CLASS_NAME" value="demo.Main"/></configuration>'
        )
    (root / "settings.gradle").touch()
    wrapper = root / "gradlew"
    wrapper.write_text("#!/bin/sh\ntouch invoked\nexit 42\n")
    wrapper.chmod(0o755)
    session(root, ["runs", "show"], [
        ("", "Enter the number to show"),
        ("/bingo\n", "2  Bingo"),
        ("2\n", "demo.Main"),
    ])
    session(root, ["runs"], [
        ("", "r <number> Run"),
        ("r 0\n", "runs run 0 --trust"),
    ], expected_status=6)
    session(root, ["runs", "run", "--trust"], [
        ("", "Enter the number to run"),
        ("q\n", ""),
    ])
    assert not (root / "invoked").exists()

    for shell in ["bash", "zsh"]:
        if shell == "bash":
            command = ["bash", "--noprofile", "--norc", "-i"]
            # Bash 3.2 cannot source a script from process substitution.
            init = 'eval "$(runs completion bash)"'
        else:
            command = ["zsh", "-f", "-i"]
            init = 'autoload -Uz compinit; compinit -i -D; source <(runs completion zsh)'
        # Wait until the shell is ready for each line, including exit.
        # Split the prompt in the input so terminal echo cannot match it.
        steps = [(init + "; PS1=RUNS''PROMPT\n", "RUNSPROMPT")]
        for keys, expected in [
            ('runs --root "project space" sh\tMy\t--j\t\n', '"index":0'),
            ('runs show --root project\\ space Dan\t\n', "[1] Danger"),
            ('runs --root "project space" show "Dan\t\n', "[1] Danger"),
            ('runs --root "project space" show intellij:.run/Test\\ 2\t\n', "[2] Bingo"),
            ('runs --root "project space" show "My\t\n', "[0] My App"),
            ('runs show 2 --root proj\t\n', "[2] Bingo"),
        ]:
            steps.extend([(keys, expected), ("", "RUNSPROMPT")])
        steps.append(("exit\n", ""))
        session(root.parent, command, steps)
        assert not (root.parent / "PWN").exists()
        assert not (root / "invoked").exists()
        print(f"{shell} completion passed")

    # This fixture is a build invocation. Its wrapper gets the next line
    # after selection, even if it is already waiting in the input queue.
    (configs / "0.run.xml").write_text(
        '<configuration name="Input" type="GradleRunConfiguration">'
        '<ExternalSystemSettings><option name="externalProjectPath" value="$PROJECT_DIR$"/>'
        '<option name="taskNames"><list><option value="record"/></list></option>'
        '</ExternalSystemSettings></configuration>'
    )
    wrapper.write_text('#!/bin/sh\nread -r line\nprintf "child=%s\\n" "$line"\n')
    session(root, ["runs", "run", "--trust"], [
        ("", "Enter the number to run"),
        ("0\nsentinel\n", "child=sentinel"),
    ])
    print("Terminal selection and stdin handoff passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp)
        shutil.copy(sys.argv[1], directory / "runs")
        os.environ["PATH"] = str(directory) + os.pathsep + os.environ["PATH"]
        project = directory / "project space"
        project.mkdir()
        test(project)
