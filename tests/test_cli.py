import csv
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
STARTERS = ROOT / "cli-starters"
def json_line(value):
    return (json.dumps(value, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8")


class ContractTests:
    @classmethod
    def setUpClass(cls):
        selected = os.environ.get("TEST_CLI_LANGUAGE")
        if selected not in (None, "none", "go", "rust", "cpp"):
            raise RuntimeError("TEST_CLI_LANGUAGE must be none, go, rust, or cpp")
        if selected == "none":
            raise unittest.SkipTest("CLI toolchains disabled by TEST_CLI_LANGUAGE=none")
        if selected is not None and selected != cls.language:
            raise unittest.SkipTest("TEST_CLI_LANGUAGE selects " + selected)

        config_path = ROOT / "template.json"
        config = json.loads(config_path.read_text(encoding="utf-8")) if config_path.exists() else {}
        initialized = config.get("initialized", False) or (ROOT / "cli").is_dir()
        if initialized:
            configured = config.get("language")
            if configured not in ("go", "rust", "cpp"):
                raise RuntimeError("initialized template.json must configure a CLI language")
            if configured != cls.language:
                if selected is not None:
                    raise RuntimeError(
                        "TEST_CLI_LANGUAGE selects " + selected
                        + " but template.json configures " + configured
                    )
                raise unittest.SkipTest("initialized template selects " + configured)
            original = ROOT / "cli"
            executable_name = config["cli"]
        else:
            original = STARTERS / cls.language
            executable_name = "component-cli"
        if not original.is_dir():
            raise RuntimeError("missing CLI source directory: " + str(original))

        def unavailable(message):
            if selected is not None:
                raise RuntimeError("selected " + cls.language + " toolchain unavailable: " + message)
            raise unittest.SkipTest("unavailable toolchain: " + message)

        missing = [tool for tool in cls.tools if shutil.which(tool) is None]
        if missing:
            unavailable(", ".join(missing))
        compiler = None
        if cls.language == "cpp" and os.name != "nt":
            compiler = next(
                (shutil.which(tool) for tool in ("c++", "g++", "clang++") if shutil.which(tool)),
                None,
            )
            if compiler is None:
                unavailable("C++17 compiler")
        scratch = tempfile.TemporaryDirectory(prefix=".cli-test path ", dir=Path(__file__).parent)
        cls.addClassCleanup(scratch.cleanup)
        root = Path(scratch.name)
        source = root / "source"
        shutil.copytree(original, source)
        environment = os.environ.copy()
        executable_name += ".exe" if os.name == "nt" else ""
        execution_directory = root / "executables with spaces"
        execution_directory.mkdir()
        cls.executable = execution_directory / executable_name
        if cls.language == "go":
            environment.pop("GOOS", None)
            environment.pop("GOARCH", None)
            environment["CGO_ENABLED"] = "0"
            environment.update(
                GOCACHE=str(root / "go-cache"),
                GOPATH=str(root / "go-path"),
                GOTOOLCHAIN="local",
                GOPROXY="off",
                GOSUMDB="off",
            )
            commands = [["go", "build", "-o", str(cls.executable), "."]]
        elif cls.language == "rust":
            environment.pop("CARGO_BUILD_TARGET", None)
            environment["CARGO_TARGET_DIR"] = str(root / "target")
            built_executable = root / "target" / "release" / executable_name
            commands = [["cargo", "build", "--release", "--locked"]]
        else:
            build = root / "build"
            built_executable = build / executable_name
            commands = [
                ["cmake", "-S", str(source), "-B", str(build),
                 "-DCMAKE_BUILD_TYPE=Release",
                 *([] if os.name == "nt" else ["-DCMAKE_CXX_COMPILER=" + compiler]),
                 *(["-A", "x64"] if os.name == "nt" else [])],
                ["cmake", "--build", str(build), "--config", "Release"],
            ]
        for command in commands:
            # A cold release build can take several minutes on hosted runners.
            result = subprocess.run(
                command, cwd=source, env=environment, capture_output=True, timeout=900
            )
            if result.returncode:
                raise RuntimeError(
                    "build failed: " + repr(command) + "\n"
                    + result.stdout.decode("utf-8", errors="replace")
                    + result.stderr.decode("utf-8", errors="replace")
                )
        if cls.language == "cpp" and not built_executable.exists():
            built_executable = build / "Release" / executable_name
        if cls.language != "go":
            shutil.copy2(built_executable, cls.executable)

    def assert_result(self, arguments, status, stdout, stderr):
        result = subprocess.run(
            [os.fspath(self.executable), *arguments], capture_output=True, timeout=10
        )
        self.assertEqual(result.returncode, status)
        self.assertEqual(result.stdout, stdout)
        self.assertEqual(result.stderr, stderr)

    def test_version(self):
        self.assert_result(["--version"], 0, b'{"protocol":1,"version":"21.0.1"}\n', b"")

    def read(self, data, *options):
        result = subprocess.run([os.fspath(self.executable), "read", "--input", "-", *options],
                                input=data, capture_output=True, timeout=30)
        stream = result.stdout if result.returncode == 0 else result.stderr
        return result.returncode, json.loads(stream)

    def test_matches_python_csv_writer(self):
        table = [["a", "b", "c"],
                 ["x,y", 'say "hi"', "l1\r\nl2"],
                 ["", " padded ", "世界 😀"],
                 ["semi;colon", "tab\there", "l1\nl2\rl3"]]
        for delimiter in ",;\t|":
            with self.subTest(delimiter=delimiter):
                text = io.StringIO(newline="")
                csv.writer(text, delimiter=delimiter).writerows(table)
                status, out = self.read(text.getvalue().encode(), "--delimiter", delimiter)
                self.assertEqual((status, out["headers"], out["rows"]), (0, table[0], table[1:]))

    def test_large_multiline_table(self):
        rows = b"".join(b'%d,"line one\nline, two"\r\n' % i for i in range(50000))
        status, out = self.read(b"n,text\r\n" + rows)
        self.assertEqual((status, len(out["rows"]), out["lines"][-1]), (0, 50000, 100000))

    def test_preamble(self):
        data = b'\xef\xbb\xbf--,--\n"never closed\n\nType,Fee\nOrder,--\n'
        status, out = self.read(data, "--require", "Type", "--null", "--")
        self.assertEqual((status, out["headerLine"], out["rows"]), (0, 4, [["Order", None]]))

    def test_failures(self):
        for data, options, status, code in (
                (b'a\n"x\n', (), 4, "unterminated_quote"),
                (b"a\n\xff\n", (), 4, "invalid_encoding"),
                (b"a\n", ("--require", "Type"), 5, "header_not_found"),
                (b"a,b\n1,2\n", ("--max-bytes", "3"), 6, "resource_limit"),
                (b"", ("--delimiter", '"'), 2, "invalid_arguments")):
            with self.subTest(code=code):
                actual, out = self.read(data, *options)
                self.assertEqual((actual, out["error"]["code"]), (status, code))


class GoCLI(ContractTests, unittest.TestCase):
    language = "go"
    tools = ("go",)


class RustCLI(ContractTests, unittest.TestCase):
    language = "rust"
    tools = ("cargo", "rustc")


class CppCLI(ContractTests, unittest.TestCase):
    language = "cpp"
    tools = ("cmake",)


if __name__ == "__main__":
    unittest.main()
