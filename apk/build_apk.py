import os
import shutil
import subprocess
import urllib.request
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
PROJECT = ROOT.parent
SDK = Path(os.environ["LOCALAPPDATA"]) / "Android" / "Sdk"
BT = SDK / "build-tools" / "34.0.0"
ANDROID = SDK / "platforms" / "android-34" / "android.jar"
WORK = ROOT / "build"
JSCH = ROOT / "jsch-0.1.55.jar"
JSCH_URL = "https://repo1.maven.org/maven2/com/jcraft/jsch/0.1.55/jsch-0.1.55.jar"
ZXING = ROOT / "zxing-core-3.5.3.jar"
ZXING_URL = "https://repo1.maven.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar"


def run(args, **kwargs):
    print("+", " ".join(str(a) for a in args))
    subprocess.check_call(args, **kwargs)


def main():
    if WORK.exists():
        shutil.rmtree(WORK)
    classes = WORK / "classes"
    classes.mkdir(parents=True)
    if not JSCH.exists():
        print("download jsch")
        urllib.request.urlretrieve(JSCH_URL, JSCH)
    if not ZXING.exists():
        print("download zxing")
        urllib.request.urlretrieve(ZXING_URL, ZXING)
    run(["go", "test", "./cmd/link"], cwd=PROJECT)
    out = WORK / "q05-link"
    env = os.environ.copy()
    env["GOOS"] = "linux"
    env["GOARCH"] = "arm64"
    env["CGO_ENABLED"] = "0"
    run(["go", "build", "-o", str(out), "./cmd/link"], cwd=PROJECT, env=env)
    assets = WORK / "assets"
    assets.mkdir()
    shutil.copy(out, assets / "q05-link")
    shutil.copy(PROJECT / "certs" / "ca.crt", assets / "ca.crt")
    client = (PROJECT / "kit" / "sidecar" / "wttspClient").read_bytes()
    if client[0x57628:0x5762C] != bytes.fromhex("08008052"):
        raise SystemExit("wttspClient cannot reach the local forwarder")
    (assets / "wttspClient").write_bytes(client)
    banned = {"car.crt", "car.key", "link.crt", "link.key"}
    packed_names = {item.name for item in assets.iterdir()}
    if packed_names & banned:
        raise SystemExit("the car certificate is issued on the board, not packed")

    java_files = list((ROOT / "src").rglob("*.java"))
    classpath = str(ANDROID) + os.pathsep + str(JSCH) + os.pathsep + str(ZXING)
    run(["javac", "--release", "17", "-encoding", "UTF-8", "-cp", classpath, "-d", str(classes), *java_files])
    dex = WORK / "dex"
    dex.mkdir()
    class_files = list(classes.rglob("*.class"))
    run([str(BT / "d8.bat"), "--lib", str(ANDROID), "--output", str(dex), *class_files, str(JSCH), str(ZXING)])

    unsigned = WORK / "unsigned.apk"
    run([str(BT / "aapt2.exe"), "link", "-o", str(unsigned), "-I", str(ANDROID), "--manifest", str(ROOT / "AndroidManifest.xml")])
    packed = WORK / "packed.apk"
    with zipfile.ZipFile(unsigned, "r") as src, zipfile.ZipFile(packed, "w") as dst:
        for item in src.infolist():
            dst.writestr(item, src.read(item.filename))
        dst.write(dex / "classes.dex", "classes.dex")
        for asset in assets.iterdir():
            dst.write(asset, "assets/" + asset.name)

    aligned = WORK / "aligned.apk"
    run([str(BT / "zipalign.exe"), "-f", "4", str(packed), str(aligned)])
    ks = ROOT / "debug.keystore"
    if not ks.exists():
        run(["keytool", "-genkeypair", "-keystore", str(ks), "-storepass", "android", "-keypass", "android", "-alias", "debug", "-dname", "CN=q05", "-keyalg", "RSA", "-keysize", "2048", "-validity", "3650"])
    apk = ROOT / "q05-link.apk"
    run([str(BT / "apksigner.bat"), "sign", "--ks", str(ks), "--ks-pass", "pass:android", "--key-pass", "pass:android", "--out", str(apk), str(aligned)])
    print("apk", apk)


if __name__ == "__main__":
    main()
