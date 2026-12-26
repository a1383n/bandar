"""Opt-in real CLI checks against a disposable local proxy and synthetic packages."""
import base64
import collections
import hashlib
import io
import json
import os
import pathlib
import shutil
import socket
import ssl
import urllib.error
import subprocess
import sys
import tarfile
import tempfile
import threading
import time
import urllib.request
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

package = {"name": "bandar-fixture", "version": "1.0.0"}
tarball = "/bandar-fixture/-/bandar-fixture-1.0.0.tgz"
php = {"name": "bandar/fixture", "version": "1.0.0", "type": "library"}
tar = io.BytesIO()
with tarfile.open(fileobj=tar, mode="w:gz") as archive:
    payload = json.dumps(package).encode()
    entry = tarfile.TarInfo("package/package.json")
    entry.size = len(payload)
    archive.addfile(entry, io.BytesIO(payload))
zipdata = io.BytesIO()
with zipfile.ZipFile(zipdata, "w") as archive:
    archive.writestr("fixture/composer.json", json.dumps(php))

hits = collections.Counter()


class Origin(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        path = self.path.partition("?")[0]
        hits[path] += 1
        dist = {"tarball": origin + tarball, "shasum": hashlib.sha1(tar.getvalue()).hexdigest(),
                "integrity": "sha512-" + base64.b64encode(hashlib.sha512(tar.getvalue()).digest()).decode()}
        version = dict(package, dist=dist)
        php_version = dict(php, dist={"url": origin + "/fixture.zip", "type": "zip"})
        routes = {
            "/bandar-fixture": {"name": package["name"], "versions": {"1.0.0": version},
                                "dist-tags": {"latest": "1.0.0"}},
            "/packages.json": {"packages": {}, "metadata-url": "/p2/%package%.json"},
            "/p2/bandar/fixture.json": {"packages": {"bandar/fixture": [php_version]}},
            tarball: tar.getvalue(), "/fixture.zip": zipdata.getvalue(),
            "/-/v1/search": {"objects": [{"package": dict(package, description="test", links={}, maintainers=[])}], "total": 1},
            "/search.json": {"results": [{"name": "bandar/fixture", "description": "test"}], "total": 1},
        }
        if path not in routes:
            self.send_error(404)
            return
        data = routes[path]
        if isinstance(data, bytes):
            mime = "application/octet-stream"
        else:
            mime = "application/json"
            data = json.dumps(data).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Content-Type", mime)
        self.send_header("Cache-Control", "public, max-age=3600")
        self.end_headers()
        self.wfile.write(data)


class TLSProxy(BaseHTTPRequestHandler):
    def do_GET(self):
        try:
            response = urllib.request.urlopen(base + self.path, timeout=10)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            self.send_response(response.status)
            for key in ("Content-Length", "Content-Type"):
                if key in response.headers:
                    self.send_header(key, response.headers[key])
            self.end_headers()
            shutil.copyfileobj(response, self.wfile)


def check(tool, root, base):
    exe = shutil.which(tool)
    if not exe:
        raise RuntimeError("missing " + tool)
    work = root / tool
    work.mkdir()
    registry = base + "/repositories/js/"
    (work / ".npmrc").write_text(f"registry={registry}\naudit=false\nfund=false\nignore-scripts=true\n")
    (work / "package.json").write_text(json.dumps({"name": "test-client", "private": True,
                                                 "dependencies": {"bandar-fixture": "1.0.0"}}))
    (work / "composer.json").write_text(json.dumps({
        "repositories": [{"type": "composer", "url": public},
                         {"packagist.org": False}],
        "config": {"secure-http": True}, "require": {"bandar/fixture": "1.0.0"}}))
    env = dict(os.environ, COMPOSER_HOME=str(work / "home"), COMPOSER_CAFILE=str(cert),
               npm_config_registry=registry, YARN_REGISTRY=registry, NO_PROXY="localhost,127.0.0.1")
    def run(*args):
        subprocess.run([exe, *args], cwd=work, env=env, timeout=60, check=True)

    run("--version")
    if tool == "npm":
        # Start with a pre-existing standard registry URL, before any metadata GET.
        lock = work / "package-lock.json"
        frozen = json.dumps({"name": "test-client", "lockfileVersion": 3, "packages": {
            "": json.loads((work / "package.json").read_text()),
            "node_modules/bandar-fixture": {
                "version": "1.0.0", "resolved": registry.rstrip("/") + tarball,
                "integrity": "sha512-" + base64.b64encode(hashlib.sha512(tar.getvalue()).digest()).decode()
            }
        }}).encode()
        lock.write_bytes(frozen)
        env["npm_config_cache"] = str(work / "frozen-cache")
        run("ci", "--ignore-scripts")
        assert lock.read_bytes() == frozen
        assert json.loads((work / "node_modules/bandar-fixture/package.json").read_text()) == package
        shutil.rmtree(work / "node_modules")
        lock.unlink()  # Keep the original clean-install and generated-link checks below.
    for step in (0, 1):
        cache = str(work / f"cache{step}")
        env.update(npm_config_cache=cache, YARN_CACHE_FOLDER=cache, BUN_INSTALL_CACHE_DIR=cache,
                   COMPOSER_CACHE_DIR=cache)
        if tool == "composer":
            run("install", "--no-plugins", "--no-scripts", "--no-interaction", "--prefer-dist")
            target = work / "vendor"
            assert (target / "bandar/fixture/composer.json").exists()
        else:
            args = ["ci" if step and tool == "npm" else "install", "--ignore-scripts"]
            if step and tool != "npm":
                args.append("--frozen-lockfile")
            if tool == "bun":
                args.extend(["--registry", registry])
            if tool == "pnpm":
                args.extend(["--store-dir", cache])
            run(*args)
            target = work / "node_modules"
            assert (target / "bandar-fixture/package.json").exists()
        shutil.rmtree(target)
        assert hits["/fixture.zip" if tool == "composer" else tarball] == 1, hits
    if tool == "composer":
        run("show", "--all", "bandar/fixture", "--no-plugins")
        run("search", "fixture", "--no-plugins")
        run("update", "--no-plugins", "--no-scripts", "--no-interaction", "--prefer-dist")
    if tool == "npm":
        run("view", package["name"], "version")
        run("search", "bandar-fixture", "--json")
        run("update", "--ignore-scripts")
    print(tool, "passed", dict(hits), flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Origin) as server:
        root = pathlib.Path(tmp)
        container = os.environ.get("TEST_DOCKER") == "1"
        host = "host.docker.internal" if container else "127.0.0.1"
        origin = f"http://{host}:{server.server_port}"
        threading.Thread(target=server.serve_forever, daemon=True).start()
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            listen = f"127.0.0.1:{sock.getsockname()[1]}"
        base = "http://" + listen
        cert, key = root / "test.pem", root / "key.pem"
        openssl = shutil.which("openssl") or "C:/Program Files/Git/usr/bin/openssl.exe"
        subprocess.run([openssl, "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                        "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
                        "-days", "1", "-keyout", str(key), "-out", str(cert)], check=True,
                       stderr=subprocess.PIPE)
        tls = ThreadingHTTPServer(("127.0.0.1", 0), TLSProxy)
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.load_cert_chain(cert, key)
        tls.socket = context.wrap_socket(tls.socket, server_side=True)
        threading.Thread(target=tls.serve_forever, daemon=True).start()
        public = f"https://127.0.0.1:{tls.server_port}/repositories/php/"
        config = root / "test.yaml"
        config.write_text(json.dumps({"listen": listen, "data": str(root / "data"),
            "repositories": [{"name": name, "type": kind, "upstream": origin, "allow_private": True,
                              "public_url": public if name == "php" else ""}
                             for name, kind in [("js", "npm"), ("php", "composer")]]}))
        env = {k: v for k, v in os.environ.items() if not k.startswith("BANDAR_")}
        binary = pathlib.Path(sys.argv[1]).resolve()
        command = [str(binary), "serve", "-config", str(config)]
        if container:
            name = f"bandar-clients-{os.getpid()}"
            command = ["docker", "run", "--rm", "--name", name, "-p", listen + ":8080",
                       "-e", "BANDAR_LISTEN=0.0.0.0:8080", "-e", "BANDAR_DATA=/tmp/data",
                       "-v", f"{binary}:/bandar:ro", "-v", f"{config}:/test.yaml:ro",
                       "bandar-devtools", "/bandar", "serve", "-config", "/test.yaml"]
        proc = subprocess.Popen(command, cwd=root, env=env)
        failed = []
        try:
            for attempt in range(50):
                if proc.poll() is not None:
                    raise RuntimeError("Bandar exited")
                try:
                    with urllib.request.urlopen(base + "/readyz", timeout=1):
                        break
                except OSError:
                    time.sleep(.1)
            for client in sys.argv[2:] or ["npm", "yarn", "pnpm", "bun", "composer"]:
                try:
                    check(client, root, base)
                except Exception as exc:
                    print(client, exc, flush=True)
                    failed.append(client)
        finally:
            if container:
                subprocess.run(["docker", "stop", name], check=True)
            else:
                proc.terminate()
            proc.wait(timeout=10)
            server.shutdown()
            tls.shutdown()
            tls.server_close()
        if failed:
            sys.exit("failed: " + ", ".join(failed))
