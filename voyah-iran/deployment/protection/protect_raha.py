"""Local-only application protection with an app_process dependency boundary. Python 3.10+ and JDK 17+.

Never builds the app, signs it, replaces the release APK, or updates the installer.
The reference APK and its matching R8 mapping are mandatory inputs.
"""
import argparse
import hashlib
import io
import json
import re
import shutil
import struct
import subprocess
import sys
import urllib.request
import uuid
import zipfile
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VERSION = "v2.21.0"
ARCHIVE_SHA = "11d07c39ab5061e361f8df1b0665defdb29cab8b5314781a1bdab383f48517f3"
JAR_SHA = "8b5a93d3452d90ab06bce4e15e5bc701de63885acb7e3b68375b576a1b246a92"
SOURCE_SHA = "a387e669ca09b900ed4b43779e8d2b0cea662a06b2fc566366a9b402786caa30"
REPO = "https://github.com/luoyesiqiu/dpt-shell"
CORE = re.compile(r"com\.abrar\.raha\.(?:RahaCommandRecognizer|RahaNavigationRecognizer|RahaPhase\w+Recognizer|Raha\w*Vocabulary)(?:\$.*)?$")
BRIDGE = "Lcom/abrar/voyahiran/core/bridge/BridgeServer;"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def fetch(url, expected, path):
    if not path.exists():
        print("Download:", url, flush=True)
        req = urllib.request.Request(url, headers={"User-Agent": "VoyahIran-DPT-setup"})
        with urllib.request.urlopen(req, timeout=120) as response:
            data = response.read()
        require(digest(data) == expected, "Download hash mismatch: " + path.name)
        path.write_bytes(data)
    require(digest(path.read_bytes()) == expected, "Cached file hash mismatch: " + str(path))
    return path.read_bytes()


def tool_failure(message, logfile):
    """Expose the captured tool failure in IDE output, including exit-zero failures."""
    tail = ""
    if logfile.is_file():
        with logfile.open("rb") as stream:
            stream.seek(0, 2)
            stream.seek(max(0, stream.tell() - 16000))
            tail = stream.read().decode("utf-8", errors="replace")
        tail = "\n".join(tail.splitlines()[-100:])
    raise RuntimeError(f"{message}\nFull protection log: {logfile}\n--- DPT log tail ---\n{tail}")


def run(args, cwd, logfile, timeout=600):
    # No signing passwords ever enter this process or its log.
    with logfile.open("ab") as log:
        log.write((json.dumps([str(a) for a in args]) + "\n").encode())
        log.flush()
        result = subprocess.run([str(a) for a in args], cwd=cwd, stdout=log,
                                stderr=subprocess.STDOUT, timeout=timeout)
    if result.returncode != 0:
        tool_failure(f"Tool failed with exit code {result.returncode}", logfile)


def compiler_classpath(jar, directory, required=()):
    """Avoid javac ZipFileSystem.close AccessDeniedException on Windows JDK 21.

    Only compiler inputs are unpacked; DPT execution and its verified JAR remain
    unchanged. A fresh directory prevents stale classes from entering the build.
    """
    directory = directory.resolve()
    directory.mkdir()
    extracted = set()
    with zipfile.ZipFile(jar) as archive:
        for item in archive.infolist():
            if not item.filename.endswith(".class") or item.filename.startswith("META-INF/"):
                continue
            destination = (directory / item.filename).resolve()
            require(destination.is_relative_to(directory.resolve()), "Invalid compiler class path")
            destination.parent.mkdir(parents=True, exist_ok=True)
            content = archive.read(item)
            destination.write_bytes(content)
            require(destination.read_bytes() == content, "Compiler class extraction mismatch: " + item.filename)
            extracted.add(item.filename)
    missing = sorted(set(required) - extracted)
    require(not missing, "Compiler classpath is incomplete: " + ", ".join(missing))
    return directory


def prepare_tool(java, cache, log):
    cache.mkdir(parents=True, exist_ok=True)
    archive = fetch(f"{REPO}/releases/download/{VERSION}/dpt-shell-{VERSION}.zip",
                    ARCHIVE_SHA, cache / "upstream.zip")
    # Fresh extraction avoids trusting previously modified local shell binaries.
    directory = cache / ("tool-" + uuid.uuid4().hex)
    directory.mkdir()
    with zipfile.ZipFile(io.BytesIO(archive)) as z:
        for name in z.namelist():
            dest = (directory / name).resolve()
            require(dest.is_relative_to(directory.resolve()), "Invalid archive path")
        z.extractall(directory)
    tool = directory / "executable"
    original = tool / "dpt.jar"
    require(digest(original.read_bytes()) == JAR_SHA, "Unexpected upstream JAR")
    source = fetch(f"https://raw.githubusercontent.com/luoyesiqiu/dpt-shell/{VERSION}/"
                   "dpt/src/main/java/com/luoye/dpt/dex/ReflectionClinitInjector.java",
                   SOURCE_SHA, cache / "ReflectionClinitInjector.upstream.java").decode("utf-8")
    old = "return SKIPPED_CLASS_TYPES.contains(classType);"
    require(source.count(old) == 1, "DPT source changed; review compatibility patch")
    source = source.replace(old, "return SKIPPED_CLASS_TYPES.contains(classType)\n"
                            "                || com.luoye.dpt.config.ProtectRules.getInstance().matchRules(classType);")
    src = directory / "ReflectionClinitInjector.java"
    src.write_text(source, encoding="utf-8")
    classes = directory / "patch-classes"
    classes.mkdir()
    javac = java.with_name("javac.exe" if sys.platform == "win32" else "javac")
    require(javac.exists(), "A full JDK is required, not only a Java runtime")
    classpath = compiler_classpath(original, directory / "compiler-classpath", (
        "com/android/tools/smali/dexlib2/Opcode.class",
        "com/android/tools/smali/dexlib2/builder/MutableMethodImplementation.class",
        "com/luoye/dpt/config/ProtectRules.class",
        "com/luoye/dpt/dex/DexStringDecryptBuilder.class"))
    run([javac, "-proc:none", "-encoding", "UTF-8", "--release", "17", "-cp", classpath,
         "-d", classes, src], directory, log)
    patched = tool / "dpt-voyah.jar"
    replacements = {p.relative_to(classes).as_posix(): p.read_bytes()
                    for p in classes.rglob("*.class")}
    require("com/luoye/dpt/dex/ReflectionClinitInjector.class" in replacements, "Missing patch class")
    with zipfile.ZipFile(original) as zin, zipfile.ZipFile(patched, "w") as zout:
        for item in zin.infolist():
            if item.filename not in replacements:
                zout.writestr(item, zin.read(item.filename))
        for name, data in replacements.items():
            zout.writestr(name, data, compress_type=zipfile.ZIP_DEFLATED)
    return patched


def read_dex(data):
    """Read class/method inventory for static verification, not a decompiler."""
    require(data.startswith(b"dex\n"), "Unsupported DEX format")
    u32 = lambda offset: struct.unpack_from("<I", data, offset)[0]

    def uleb(offset):
        value = shift = 0
        while True:
            part = data[offset]
            offset += 1
            value |= (part & 127) << shift
            if part < 128:
                return value, offset
            shift += 7
            require(shift < 35, "Invalid DEX integer")

    strings = []
    for i in range(u32(56)):
        off = u32(u32(60) + i * 4)
        _, off = uleb(off)
        strings.append(data[off:data.index(b"\0", off)].decode("utf-8", errors="replace"))
    types = [strings[u32(u32(68) + i * 4)] for i in range(u32(64))]
    method_names = [strings[u32(u32(92) + i * 8 + 4)] for i in range(u32(88))]
    classes = {}
    for i in range(u32(96)):
        off = u32(100) + i * 32
        name, cdata = types[u32(off)], u32(off + 24)
        methods = []
        if cdata:
            sizes = []
            for _ in range(4):
                size, cdata = uleb(cdata)
                sizes.append(size)
            for _ in range(sizes[0] + sizes[1]):
                _, cdata = uleb(cdata)
                _, cdata = uleb(cdata)
            for count in sizes[2:]:
                index = 0
                for _ in range(count):
                    delta, cdata = uleb(cdata)
                    index += delta
                    flags, cdata = uleb(cdata)
                    code, cdata = uleb(cdata)
                    methods.append((method_names[index], flags, u32(code + 12) if code else 0))
        classes[name] = sorted(methods)
    return classes, strings


def apk_inventory(path):
    classes, strings = {}, []
    with zipfile.ZipFile(path) as z:
        for name in z.namelist():
            if re.fullmatch(r"classes\d*\.dex", name):
                found, texts = read_dex(z.read(name))
                require(not classes.keys() & found.keys(), "Duplicate DEX class")
                classes.update(found)
                strings.extend(texts)
    return classes, strings


def synthetic_descriptors(mapping):
    """R8 lambda holders can be shared across unrelated classes/processes."""
    result = set()
    owner = None
    class_metadata = False
    for line in mapping.splitlines():
        match = re.fullmatch(r"(\S+) -> (\S+):", line)
        if match:
            owner = "L" + match[2].replace(".", "/") + ";"
            class_metadata = True
            if "$$ExternalSynthetic" in match[1]:
                result.add(owner)
        elif class_metadata and line.startswith("#"):
            if '"id":"com.android.tools.r8.synthesized"' in line.replace(" ", ""):
                result.add(owner)
        elif line.strip():
            class_metadata = False
    return result


def protected_original(name):
    return CORE.fullmatch(name) and "$$ExternalSynthetic" not in name


def choose_targets(mapping, strings, inventory):
    match = re.search(r"^# pg_map_id: (\S+)", mapping, re.M)
    require(match, "R8 mapping ID missing")
    markers = [json.loads(s[4:]) for s in strings if s.startswith("~~R8{")]
    require(any(m.get("pg-map-id") == match[1] for m in markers),
            "APK and R8 mapping do not match. Use mapping from this exact APK build.")
    targets = {}
    shared_synthetics = synthetic_descriptors(mapping)
    for line in mapping.splitlines():
        m = re.fullmatch(r"(\S+) -> (\S+):", line)
        if m and protected_original(m[1]) and "REMOVED" not in m[2]:
            descriptor = "L" + m[2].replace(".", "/") + ";"
            if descriptor in inventory and descriptor not in shared_synthetics:
                targets.setdefault(descriptor, []).append(m[1])
    require(any("com.abrar.raha.RahaCommandRecognizer" in names for names in targets.values()),
            "Main Raha recognizer missing from target list")
    require(len(targets) >= 6, "Unexpectedly small Raha target list")
    require(BRIDGE not in targets and BRIDGE in inventory, "Root bridge missing or selected for protection")
    # Fail closed on a merged non-Raha class sharing a selected output class.
    for line in mapping.splitlines():
        m = re.fullmatch(r"(\S+) -> (\S+):", line)
        if m and "L" + m[2].replace(".", "/") + ";" in targets:
            require(protected_original(m[1]), "R8 merged protected and shared code: " + m[1])
    # Merged lambdas can have a single class header; also check method owners.
    owner = None
    for line in mapping.splitlines():
        m = re.fullmatch(r"(\S+) -> (\S+):", line)
        if m:
            owner = "L" + m[2].replace(".", "/") + ";"
        elif owner in targets:
            for original in re.findall(r"(com\.abrar\.[\w.$]+)\.[\w$<>]+\(", line):
                require(not original.startswith("com.abrar.voyahiran."),
                        "Protected class contains shared app method: " + original)
    # R8 may inline an original method into a class bearing an unrelated name.
    # Type mentions in fields/parameters alone are fine; only method owners count.
    owner = None
    leaks = set()
    for line in mapping.splitlines():
        m = re.fullmatch(r"(\S+) -> (\S+):", line)
        if m:
            owner = "L" + m[2].replace(".", "/") + ";"
        elif owner in inventory and owner not in targets:
            for original in re.findall(r"(com\.abrar\.raha\.[\w$]+)\.[\w$<>]+\(", line):
                if protected_original(original):
                    leaks.add(owner)
    require(not leaks, "Raha methods were inlined/merged into unprotected classes: "
            + ", ".join(sorted(leaks)) + ". Rebuild Release with the updated protection keep rules.")
    return targets, match[1]


def dependency_graph(java, tool, apk, output, log):
    """Analyze the final R8 DEX, not source-level guesses about shared dependencies."""
    classes = output / "dependency-tool"
    classes.mkdir()
    source = Path(__file__).with_name("DexDependencies.java")
    javac = java.with_name("javac.exe" if sys.platform == "win32" else "javac")
    classpath = compiler_classpath(tool, output / "compiler-classpath", (
        "com/android/tools/smali/dexlib2/DexFileFactory.class",
        "com/android/tools/smali/dexlib2/iface/DexFile.class"))
    run([javac, "-proc:none", "-encoding", "UTF-8", "--release", "17", "-cp", classpath,
         "-d", classes, source], output, log)
    import os
    graph_file = output / "dependencies.tsv"
    run([java, "-cp", str(classes) + os.pathsep + str(tool), "DexDependencies", apk, graph_file], output, log)
    graph, native = {}, set()
    for line in graph_file.read_text(encoding="utf-8").splitlines():
        name, kind, *references = line.split("\t")
        require(name not in graph and kind in ("native", "ordinary"), "Invalid dependency graph")
        graph[name] = set(references)
        if kind == "native":
            native.add(name)
    return graph, native


def choose_app_targets(mapping, strings, inventory, graph, native=()):
    match = re.search(r"^# pg_map_id: (\S+)", mapping, re.M)
    require(match, "R8 mapping ID missing")
    markers = [json.loads(s[4:]) for s in strings if s.startswith("~~R8{")]
    require(any(m.get("pg-map-id") == match[1] for m in markers), "APK and R8 mapping do not match")
    require(set(graph) == set(inventory), "Dependency inventory does not match APK")
    require(all(set(refs) <= graph.keys() for refs in graph.values()), "Unresolved local dependency")
    names, method_owners = {}, {}
    owner = None
    for line in mapping.splitlines():
        entry = re.fullmatch(r"(\S+) -> (\S+):", line)
        if entry:
            owner = "L" + entry[2].replace(".", "/") + ";"
            if owner in inventory:
                names.setdefault(owner, set()).add(entry[1])
        elif owner in inventory:
            method_owners.setdefault(owner, set()).update(
                re.findall(r"(com\.abrar\.[\w.$]+)\.[\w$<>]+\(", line))
    roots = {BRIDGE, "Lcom/abrar/voyahiran/core/bridge/AppInventory;"}
    require(roots <= inventory.keys(), "Root entry point missing")
    reasons = {r: "app_process entry point" for r in roots}
    for descriptor, originals in names.items():
        # All bridge-owned implementation must remain usable outside Application startup,
        # including merged/synthetic holders carrying an inlined bridge method.
        if any(n.startswith("com.abrar.voyahiran.core.bridge.") for n in originals | method_owners.get(descriptor, set())):
            reasons[descriptor] = "root bridge implementation"
    for descriptor in native:
        require(descriptor in graph, "Unknown native class")
        reasons[descriptor] = "native binding"
    queue = list(reasons)
    for descriptor in queue:
        for dependency in sorted(graph[descriptor]):
            if dependency not in reasons:
                reasons[dependency] = "dependency of " + descriptor
                queue.append(dependency)
    targets = {}
    excluded = {}
    for descriptor, originals in names.items():
        owned = any(n.startswith("com.abrar.") for n in originals)
        if not owned:
            continue
        if descriptor in reasons:
            excluded[descriptor] = {"classes": sorted(originals), "reason": reasons[descriptor]}
        elif not all(n.startswith("com.abrar.") for n in originals):
            excluded[descriptor] = {"classes": sorted(originals), "reason": "merged with third-party code"}
        else:
            targets[descriptor] = sorted(originals)
    require(targets, "No eligible application classes remain")
    require(not targets.keys() & reasons.keys(), "Protected code is reachable from an unprotected entry point")
    return targets, match[1], excluded, reasons


def validate_coverage(targets, exclusions):
    """Do not sign/package a successful but effectively unprotected application."""
    total = len(targets) + len(exclusions)
    require(total > 0 and len(targets) * 2 >= total,
            f"Protection coverage collapsed: {len(targets)}/{total} first-party DEX classes; "
            "inspect selection-report.json before publishing")
    android_only = {
        "com.abrar.voyahiran.ui.MainActivity",
        "com.abrar.voyahiran.VoyahIranApplication",
        "com.abrar.voyahiran.feature.subscription.SubscriptionRepository",
        "com.abrar.voyahiran.feature.remote.install.TBoxAssetKey",
        "com.abrar.voyahiran.feature.remote.install.TBoxPayload",
        "com.abrar.voyahiran.feature.voice.RahaService",
        "com.abrar.raha.intent.RahaIntentModel",
        "com.abrar.raha.intent.RahaExecutionConfidence",
        "com.abrar.raha.intent.RahaProtectedAssets",
        "com.abrar.raha.intent.RahaAssetKey",
        "com.abrar.raha.intent.RahaSealedCodec",
    }
    leaked = android_only & {name for entry in exclusions.values() for name in entry["classes"]}
    require(not leaked, "Android-only implementation entered root exclusions: " + ", ".join(sorted(leaked)))


def validate_raha_targets(targets, exclusions):
    selected = {name for names in targets.values() for name in names}
    old_names = {"com.abrar.raha." + name for name in ("OldRahaRecognizer", "OldRahaExtensions", "RahaCommandRecognizer")}
    all_names = selected | {name for entry in exclusions.values() for name in entry["classes"]}
    required = old_names if "com.abrar.raha.OldRahaRecognizer" in all_names else {
        "com.abrar.raha.intent." + name for name in
        ("RahaIntentModel", "RahaProtectedAssets", "RahaAssetKey", "RahaSealedCodec", "RahaExecutionConfidence")}

    require(required <= selected, "Sensitive Raha classes missing from protection: " + ", ".join(sorted(required-selected)))
    leaks = {name for entry in exclusions.values() for name in entry["classes"]
             if name.startswith("com.abrar.raha.intent.")}
    require(not leaks, "Raha intent implementation excluded: " + ", ".join(sorted(leaks)))


def validate_sealed_assets(apk):
    expected = {"model.onnx", "schema.json", "manifest.json", "vocab.txt", "contact-rules.json"}
    with zipfile.ZipFile(apk) as archive:
        names = archive.namelist()
        require(len(names) == len(set(names)), "Duplicate APK entries")
        tbox = "assets/tbox-install/payload.bin"
        require(tbox in names, "TBox installation payload missing")
        with archive.open(tbox) as stream:
            require(stream.read(8) == b"VITBOX1\0", "TBox payload must be sealed when Protection is enabled")
        if "assets/raha-engine.txt" in names and archive.read("assets/raha-engine.txt").strip() == b"rules-2.1.1":
            require(not any(n.startswith("assets/raha-intent/") for n in names), "BERT assets packaged in old Raha")
            require("raha-old-lessons.tsv" in names, "Old Raha lessons missing")
            require(archive.getinfo("raha-old-lessons.tsv").file_size > 0, "Old Raha lessons empty")
            return
        for name in expected:
            path = "assets/raha-intent/" + name
            require(path not in names, "Plaintext Raha asset packaged: " + name)
            require(path + ".sealed" in names, "Sealed Raha asset missing: " + name)
            with archive.open(path + ".sealed") as stream:
                header = stream.read(8)
            require(len(header) == 8 and header[:4] == b"RAH1", "Invalid sealed asset header")
            length = struct.unpack(">I",header[4:])[0]
            require(0 < length <= 160*1024*1024, "Invalid sealed asset length")
            require(archive.getinfo(path + ".sealed").file_size == 8 + length + ((length+65535)//65536)*28,
                    "Truncated sealed asset")
        unexpected = [n for n in names if n.startswith("assets/raha-intent/") and not n.endswith("/")
                      and n.split('/')[-1] not in {x+".sealed" for x in expected}
                      and n.split('/')[-1] not in {"LICENSE-APACHE-2.0.txt","NOTICE.txt","ONNXRUNTIME-NOTICE.txt"}]
        require(not unexpected, "Unexpected Raha asset: " + ", ".join(unexpected))


def native_abis(apk):
    with zipfile.ZipFile(apk) as archive:
        return {name.split("/")[1] for name in archive.namelist()
                if name.startswith("lib/") and name.endswith(".so")}


def dpt_abi_options(apk):
    # DPT otherwise adds its shell for every ABI, undoing Gradle's filtering.
    names = {"arm": "armeabi-v7a", "arm64": "arm64-v8a", "x86": "x86", "x86_64": "x86_64"}
    present = native_abis(apk)
    if not present:
        return []
    excluded = [name for name, abi in names.items() if abi not in present]
    return ["-e", ",".join(excluded)] if excluded else []


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--java", required=True, type=Path)
    parser.add_argument("--apk", type=Path, default=ROOT / "app/release/app-release.apk")
    parser.add_argument("--mapping", type=Path, default=ROOT / "app/build/outputs/mapping/release/mapping.txt")
    parser.add_argument("--cache", type=Path, default=ROOT / "build/dpt-cache")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    apk, java = args.apk.resolve(), args.java.resolve()
    require(apk.is_file() and java.is_file(), "Input APK or Java executable missing")
    validate_sealed_assets(apk)
    inventory, strings = apk_inventory(apk)
    mapping = args.mapping.read_text(encoding="utf-8")
    output = (args.output or ROOT / "build/raha-protected" /
              (datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S") + "-" + uuid.uuid4().hex[:8])).resolve()
    require(not output.exists(), "Output directory already exists; choose a new one")
    output.mkdir(parents=True)
    log = output / "protection.log"
    source_hash = digest(apk.read_bytes())
    shutil.copy2(apk, output / "input.apk")
    shutil.copy2(args.mapping, output / "mapping.txt")
    tool = prepare_tool(java, args.cache.resolve(), log)
    graph, native = dependency_graph(java, tool, apk, output, log)
    targets, map_id, exclusions, root_closure = choose_app_targets(mapping, strings, inventory, graph, native)
    (output / "selection-report.json").write_text(json.dumps({
        "protected_classes": targets, "first_party_exclusions": exclusions,
        "root_dependency_closure": root_closure,
    }, indent=2), encoding="utf-8")
    validate_coverage(targets, exclusions)
    validate_raha_targets(targets, exclusions)
    # Java regex matches the whole descriptor. Everything except these classes is excluded.
    rules = output / "exclude.rules"
    rules.write_text("(?!(?:" + "|".join(re.escape(t) for t in sorted(targets)) + ")$).*\n", encoding="utf-8")
    unsigned = output / "raha-protected-unsigned.apk"
    print(f"Protecting {len(targets)} application classes; original APK preserved.", flush=True)
    print(f"Protection log: {log}", flush=True)
    run([java, "-jar", tool, "-f", output / "input.apk", "-K", "-r", rules,
         "-x", *dpt_abi_options(apk), "-o", unsigned], tool.parent, log)
    if not unsigned.is_file():
        tool_failure("DPT exited successfully but did not produce the requested output APK", log)
    # Preserve the runtime's MIT notice in the redistributed APK. The signing
    # step runs zipalign again after this ZIP update.
    license_text = Path(__file__).with_name("DPT-LICENSE.txt").read_text(encoding="utf-8")
    with zipfile.ZipFile(unsigned, "a") as z:
        z.writestr("assets/NOTICE-dpt-shell.txt", f"dpt-shell {VERSION}\n{REPO}\n\n" + license_text)
    input_abis = native_abis(apk)
    if input_abis:
        require(native_abis(unsigned) == input_abis, "DPT changed the supported native ABIs")
    after, _ = apk_inventory(unsigned)
    require(not targets.keys() & after.keys(), "Protected application classes are still in ordinary DEX")
    for name, methods in inventory.items():
        if name not in targets:
            require(name in after, "Unprotected class disappeared: " + name)
            # The compatibility patch must leave bridge/vendor/other method inventories intact.
            require(after[name] == methods, "Unprotected class was modified: " + name)
    require(any(n == "main" and flags & 8 and size > 0 for n, flags, size in after[BRIDGE]),
            "Root bridge static main is missing")
    with zipfile.ZipFile(apk) as original, zipfile.ZipFile(unsigned) as protected:
        for name in original.namelist():
            if name.startswith(("lib/", "assets/", "voi-g2p/")) and not name.endswith("/"):
                require(name in protected.namelist() and original.read(name) == protected.read(name),
                        "Existing model/native asset changed: " + name)
    require(digest(apk.read_bytes()) == source_hash, "Original APK changed")
    validate_sealed_assets(unsigned)
    report = {"dpt_version": VERSION, "upstream_archive_sha256": ARCHIVE_SHA,
              "patched_tool_sha256": digest(tool.read_bytes()), "r8_mapping_id": map_id,
              "input_sha256": source_hash, "unsigned_sha256": digest(unsigned.read_bytes()),
              "protected_classes": targets, "preserved_classes": len(inventory) - len(targets),
              "static_checks": "passed", "r8_boundaries_checked": True,
              "protection_scope": "application-v2", "root_dependency_closure_checked": True,
              "raha_sensitive_classes_checked": True, "raha_sealed_assets_checked": True,
              "first_party_exclusions": exclusions,
              "root_dependency_closure": root_closure,
              "shared_synthetic_classes_preserved": sorted((synthetic_descriptors(mapping) & inventory.keys()) - targets.keys()),
              "runtime_tested": False, "signed": False,
              "limitations": ["No runtime compatibility or anti-extraction guarantee",
                              "Static mapping checks are not a proof against runtime extraction",
                              "Sealed Raha assets use a local key protected by DPT, not remote attestation",
                              "Other assets and app-process dependency closure remain outside DPT",
                              "DPT runtime signature verification is not enabled"]}
    (output / "report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print("STATIC CHECKS PASSED; unsigned, NOT ready to install:", unsigned)
    print("Sign with the existing app keystore, then test on hardware. Do not distribute mapping.txt.")


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        print("FAILED:", error, file=sys.stderr)
        sys.exit(1)
