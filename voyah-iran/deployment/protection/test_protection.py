import unittest
from protect_raha import choose_targets, choose_app_targets, validate_coverage, validate_raha_targets, validate_sealed_assets, BRIDGE


class ProtectionSelectionTests(unittest.TestCase):
    def setUp(self):
        self.names = ["RahaCommandRecognizer", "RahaPhaseTwoRecognizer",
                      "RahaPhaseThreeRecognizer", "RahaPhaseFourRecognizer",
                      "RahaPhaseFiveRecognizer", "RahaFormalVocabulary"]
        self.mapping = "# pg_map_id: test\n" + "\n".join(
            f"com.abrar.raha.{name} -> p{i}:" for i, name in enumerate(self.names))
        self.inventory = {f"Lp{i};": [] for i in range(6)} | {BRIDGE: [], "Lshared;": []}
        self.strings = ['~~R8{"pg-map-id":"test"}']

    def test_selects_only_recognizer_classes(self):
        targets, _ = choose_targets(self.mapping, self.strings, self.inventory)
        self.assertEqual(6, len(targets))
        self.assertNotIn(BRIDGE, targets)

    def test_navigation_recognizer_is_protected(self):
        mapping = self.mapping + "\ncom.abrar.raha.RahaNavigationRecognizer -> nav:"
        targets, _ = choose_targets(mapping, self.strings, self.inventory | {"Lnav;": []})
        self.assertIn("Lnav;", targets)

    def test_current_intent_keep_rule_preserves_protection_boundaries(self):
        from pathlib import Path
        rules = (Path(__file__).resolve().parents[2] / "app/proguard-rules.pro").read_text()
        self.assertIn("-keep,allowobfuscation class com.abrar.raha.intent.** { *; }", rules)

    def test_rejects_navigation_comparator_merged_into_shared_class(self):
        self.inventory["Lak;"] = []
        mapping = self.mapping + "\nexample.Shared -> ak:\n    30:31:int com.abrar.raha.RahaNavigationRecognizer$recognize$$inlined$sortedByDescending$1.compare(java.lang.Object,java.lang.Object):121:121 -> compare"
        with self.assertRaisesRegex(RuntimeError, "inlined/merged"):
            choose_targets(mapping, self.strings, self.inventory)

    def test_rejects_wrong_mapping(self):
        with self.assertRaisesRegex(RuntimeError, "do not match"):
            choose_targets(self.mapping, ['~~R8{"pg-map-id":"wrong"}'], self.inventory)

    def test_rejects_inline_leak(self):
        mapping = self.mapping + "\nexample.Shared -> shared:\n    1:3:void com.abrar.raha.RahaCommandRecognizer.normalize():1 -> a"
        with self.assertRaisesRegex(RuntimeError, "inlined/merged"):
            choose_targets(mapping, self.strings, self.inventory)

    def test_field_type_reference_is_not_inline_leak(self):
        mapping = self.mapping + "\nexample.Shared -> shared:\n    com.abrar.raha.RahaCommandRecognizer recognizer -> a"
        self.assertEqual(6, len(choose_targets(mapping, self.strings, self.inventory)[0]))

    def test_rejects_shared_class_merge(self):
        with self.assertRaisesRegex(RuntimeError, "merged protected and shared"):
            choose_targets(self.mapping + "\nexample.Shared -> p0:", self.strings, self.inventory)

    def test_preserves_shared_lambda_named_after_recognizer(self):
        # Regression: vi held both a recognizer lambda and OemSession.write$lambda$2.
        mapping = self.mapping + """
com.abrar.raha.RahaPhaseFourRecognizer$$ExternalSyntheticLambda1 -> vi:
# {"id":"com.android.tools.r8.synthesized"}
    1:3:kotlin.Unit com.abrar.voyahiran.core.bridge.RahaVehicleBridge$OemSession.write$lambda$2(java.lang.String):131 -> invoke
    1:3:java.lang.Object RahaPhaseFourRecognizer$$ExternalSyntheticLambda1.invoke(java.lang.Object):0 -> invoke
"""
        self.inventory["Lvi;"] = []
        targets, _ = choose_targets(mapping, self.strings, self.inventory)
        self.assertEqual(6, len(targets))
        self.assertNotIn("Lvi;", targets)

    def test_preserves_synthetic_identified_by_class_metadata(self):
        mapping = self.mapping + """
com.abrar.raha.RahaPhaseFourRecognizer$Generated -> generated:
# {"id":"com.android.tools.r8.synthesized"}
"""
        self.inventory["Lgenerated;"] = []
        self.assertNotIn("Lgenerated;", choose_targets(mapping, self.strings, self.inventory)[0])

    def test_rejects_foreign_method_inside_protected_class(self):
        mapping = self.mapping + """
com.abrar.raha.RahaPhaseFourRecognizer$Nested -> nested:
    1:3:void com.abrar.voyahiran.core.bridge.Other.run():1 -> a
"""
        self.inventory["Lnested;"] = []
        with self.assertRaisesRegex(RuntimeError, "shared app method"):
            choose_targets(mapping, self.strings, self.inventory)

    def test_rejects_recognizer_logic_in_unprotected_synthetic(self):
        mapping = self.mapping + """
com.abrar.raha.RahaPhaseFourRecognizer$$ExternalSyntheticLambda1 -> vi:
    1:3:void com.abrar.raha.RahaCommandRecognizer.normalize():1 -> a
"""
        self.inventory["Lvi;"] = []
        with self.assertRaisesRegex(RuntimeError, "inlined/merged"):
            choose_targets(mapping, self.strings, self.inventory)

    def test_rejects_missing_bridge(self):
        self.inventory.pop(BRIDGE)
        with self.assertRaisesRegex(RuntimeError, "Root bridge"):
            choose_targets(self.mapping, self.strings, self.inventory)


class ApplicationProtectionTests(unittest.TestCase):
    def setUp(self):
        self.root = "Lcom/abrar/voyahiran/core/bridge/AppInventory;"
        self.mapping = "# pg_map_id: test\n" + "\n".join([
            "com.abrar.voyahiran.core.bridge.BridgeServer -> com.abrar.voyahiran.core.bridge.BridgeServer:",
            "com.abrar.voyahiran.core.bridge.AppInventory -> com.abrar.voyahiran.core.bridge.AppInventory:",
            "com.abrar.voyahiran.ui.MainActivity -> ui:",
            "com.abrar.voyahiran.feature.subscription.SubscriptionRepository -> repo:",
            "com.abrar.raha.speech.SpeechLab -> speech:",
            "com.abrar.voyahiran.core.bridge.Shared -> shared:",
            "third.party.Helper -> lib:",
            "com.abrar.voyahiran.feature.navigation.Data -> data:",
            "com.abrar.raha.Generated$$ExternalSyntheticLambda1 -> lambda:",
        ])
        self.graph = {k:set() for k in [BRIDGE,self.root,"Lui;","Lrepo;","Lspeech;","Lshared;","Llib;","Ldata;","Llambda;"]}
        self.graph[BRIDGE] = {"Lshared;"}
        self.graph["Lshared;"] = {"Llib;"}
        self.graph["Llib;"] = {"Ldata;"}
        self.inventory = dict.fromkeys(self.graph, [])
        self.strings = ['~~R8{"pg-map-id":"test"}']
    def select(self, native=()):
        return choose_app_targets(self.mapping,self.strings,self.inventory,self.graph,native)
    def test_expands_beyond_raha_and_preserves_transitive_shared_code(self):
        targets,_,excluded,_ = self.select()
        self.assertEqual(set(targets), {"Lui;","Lrepo;","Lspeech;","Llambda;"})
        self.assertIn("Ldata;",excluded)
    def test_backdrop_palette_does_not_pull_window_ui_into_root(self):
        # Shared palette is a leaf; both root and UI can depend on it safely.
        self.mapping += "\ncom.abrar.voyahiran.core.compat.LauncherBackgroundPalette -> palette:"
        self.inventory['Lpalette;']=[];self.graph['Lpalette;']=set()
        self.graph['Lshared;'].add('Lpalette;');self.graph['Lui;'].add('Lpalette;')
        targets,_,excluded,_=self.select()
        self.assertIn('Lui;',targets);self.assertIn('Lpalette;',excluded)
        from pathlib import Path
        root=Path(__file__).resolve().parents[2]/'app/src/main/java/com/abrar/voyahiran'
        backdrop=(root/'core/bridge/LauncherBackdropBridge.kt').read_text()
        self.assertNotIn('LauncherWindowTheme',backdrop)
        self.assertIn('LauncherBackgroundPalette.background',backdrop)
        palette=(root/'core/compat/LauncherBackgroundPalette.kt').read_text()
        self.assertNotIn('import ',palette)
        self.assertIn('0xffe5ebf3',palette);self.assertIn('0xff000000',palette)

    def test_root_shared_synthetic_is_not_protected(self):
        self.graph['Llib;'].add('Llambda;')
        self.assertNotIn('Llambda;',self.select()[0])
    def test_native_binding_and_dependencies_stay_plain(self):
        self.graph['Lspeech;'] = {'Lrepo;'}
        targets=self.select({'Lspeech;'})[0]
        self.assertNotIn('Lspeech;',targets);self.assertNotIn('Lrepo;',targets)
    def test_root_method_merged_into_app_class_is_preserved(self):
        self.mapping += "\ncom.abrar.raha.Generated$$ExternalSyntheticLambda1 -> lambda:\n    1:2:void com.abrar.voyahiran.core.bridge.Other.run():1 -> a"
        self.assertNotIn('Llambda;',self.select()[0])
    def test_third_party_merge_is_excluded(self):
        self.mapping += "\nthird.party.Merged -> speech:"
        self.assertNotIn('Lspeech;',self.select()[0])
    def test_graph_must_cover_entire_apk(self):
        self.graph.pop('Lui;')
        with self.assertRaisesRegex(RuntimeError,'inventory'):self.select()
    def test_unresolved_edges_fail_closed(self):
        self.graph['Lui;'].add('Lmissing;')
        with self.assertRaisesRegex(RuntimeError,'Unresolved'):self.select()
    def test_missing_app_process_entry_fails(self):
        self.inventory.pop(self.root);self.graph.pop(self.root)
        with self.assertRaisesRegex(RuntimeError,'entry point'):self.select()
    def test_stale_mapping_fails(self):
        self.strings=['~~R8{"pg-map-id":"wrong"}']
        with self.assertRaisesRegex(RuntimeError,'do not match'):self.select()


class ProtectionCoverageTests(unittest.TestCase):
    def test_rejects_observed_19_class_regression(self):
        with self.assertRaisesRegex(RuntimeError, "coverage collapsed"):
            validate_coverage(dict.fromkeys(range(19)), {
                i: {"classes": [f"com.abrar.Root{i}"]} for i in range(1106)
            })

    def test_accepts_bounded_root_exclusions(self):
        validate_coverage(dict.fromkeys(range(800)), {
            i: {"classes": [f"com.abrar.Root{i}"]} for i in range(300)
        })

    def test_rejects_android_entry_even_with_high_coverage(self):
        with self.assertRaisesRegex(RuntimeError, "Android-only"):
            validate_coverage(dict.fromkeys(range(800)), {
                "Lui;": {"classes": ["com.abrar.voyahiran.ui.MainActivity"]}
            })

    def test_empty_selection_fails_closed(self):
        with self.assertRaisesRegex(RuntimeError, "coverage collapsed"):
            validate_coverage({}, {})


class RahaSealingProtectionTests(unittest.TestCase):
    def test_both_publish_platforms_require_new_checks(self):
        from pathlib import Path
        repo=Path(__file__).resolve().parents[3]
        for relative in ["voyah-iran/deployment/protection/Sign-Raha.ps1",
                         "voyah-iran-installer/build/Prepare-Payload.ps1",
                         "voyah-iran-installer-osx/build/publish.py"]:
            text=(repo/relative).read_text(encoding='utf-8-sig')
            for field in ["raha_sensitive_classes_checked","raha_sealed_assets_checked"]:
                self.assertIn(field,text,relative)

    def test_requires_every_sensitive_class_and_rejects_helpers_outside_protection(self):
        names=["RahaIntentModel","RahaProtectedAssets","RahaAssetKey","RahaSealedCodec","RahaExecutionConfidence"]
        targets={n:["com.abrar.raha.intent."+n] for n in names}
        validate_raha_targets(targets,{})
        for name in names:
            with self.assertRaisesRegex(RuntimeError,"missing"):
                validate_raha_targets({k:v for k,v in targets.items() if k!=name},{})
        with self.assertRaisesRegex(RuntimeError,"excluded"):
            validate_raha_targets(targets,{"x":{"classes":["com.abrar.raha.intent.RahaWordPiece"]}})

    def test_old_raha_keeps_rule_implementation_protected(self):
        names=["OldRahaRecognizer","OldRahaExtensions","RahaCommandRecognizer"]
        targets={n:["com.abrar.raha."+n] for n in names}
        validate_raha_targets(targets,{})
        with self.assertRaisesRegex(RuntimeError,"missing"):
            validate_raha_targets({k:v for k,v in targets.items() if k!="OldRahaExtensions"},{})

    def test_old_raha_requires_lessons_and_excludes_bert_assets(self):
        import tempfile,zipfile
        from pathlib import Path
        entries={"assets/tbox-install/payload.bin":b"VITBOX1\0"+bytes(32), "assets/raha-engine.txt":b"rules-2.1.1", "raha-old-lessons.tsv":b"lesson"}
        with tempfile.TemporaryDirectory() as temporary:
            path=Path(temporary)/"test.apk"
            def write(items):
                with zipfile.ZipFile(path,"w") as z:
                    for name,data in items.items():z.writestr(name,data)
            write(entries);validate_sealed_assets(path)
            write(entries|{"assets/raha-intent/model.onnx":b"model"})
            with self.assertRaisesRegex(RuntimeError,"BERT"):validate_sealed_assets(path)
            write({"assets/raha-engine.txt":b"rules-2.1.1", "assets/tbox-install/payload.bin":b"VITBOX1\0"+bytes(32)})
            with self.assertRaisesRegex(RuntimeError,"missing"):validate_sealed_assets(path)
            write(entries|{"assets/tbox-install/payload.bin":b"PK\x03\x04plaintext"})
            with self.assertRaisesRegex(RuntimeError,"must be sealed"):validate_sealed_assets(path)

    def test_plaintext_missing_and_truncated_assets_fail(self):
        import tempfile,zipfile,struct
        from pathlib import Path
        entries={"assets/raha-intent/"+n+".sealed":b"RAH1"+struct.pack(">I",1)+bytes(29)
                 for n in ["model.onnx","schema.json","manifest.json","vocab.txt","contact-rules.json"]}
        entries["assets/tbox-install/payload.bin"]=b"VITBOX1\0"+bytes(32)
        with tempfile.TemporaryDirectory() as temporary:
            path=Path(temporary)/"test.apk"
            def write(items):
                with zipfile.ZipFile(path,"w") as z:
                    for name,data in items.items():z.writestr(name,data)
            write(entries);validate_sealed_assets(path)
            write(entries|{"assets/raha-intent/model.onnx":b"plaintext"})
            with self.assertRaisesRegex(RuntimeError,"Plaintext"):validate_sealed_assets(path)
            write({k:v for k,v in entries.items() if not k.endswith("vocab.txt.sealed")})
            with self.assertRaisesRegex(RuntimeError,"missing"):validate_sealed_assets(path)
            write(entries|{"assets/raha-intent/model.onnx.sealed":entries["assets/raha-intent/model.onnx.sealed"][:-1]})
            with self.assertRaisesRegex(RuntimeError,"Truncated"):validate_sealed_assets(path)

if __name__ == "__main__":
    unittest.main()


class ProtectionDiagnosticsTests(unittest.TestCase):
    def test_exit_zero_missing_output_exposes_internal_log(self):
        import tempfile
        from pathlib import Path
        from protect_raha import tool_failure
        with tempfile.TemporaryDirectory() as directory:
            log = Path(directory) / "protection.log"
            log.write_text("java.nio.file.AccessDeniedException: output.apk\n", encoding="utf-8")
            with self.assertRaisesRegex(RuntimeError, "AccessDeniedException"):
                tool_failure("DPT output missing", log)

    def test_log_tail_is_bounded_and_handles_non_utf8(self):
        import tempfile
        from pathlib import Path
        from protect_raha import tool_failure
        with tempfile.TemporaryDirectory() as directory:
            log = Path(directory) / "protection.log"
            log.write_bytes(b"x" * 100000 + b"\nerror: \xff\n")
            with self.assertRaises(RuntimeError) as raised:
                tool_failure("DPT output missing", log)
            self.assertLess(len(str(raised.exception)), 17000)
            self.assertIn("error:", str(raised.exception))


class CompilerClasspathTests(unittest.TestCase):
    def test_extracts_exact_classes_not_processors_or_resources(self):
        import tempfile, zipfile
        from pathlib import Path
        from protect_raha import compiler_classpath
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            jar = root / "tool.jar"
            with zipfile.ZipFile(jar, "w") as z:
                z.writestr("example/Nested$Class.class", b"exact class bytes")
                z.writestr("META-INF/services/javax.annotation.processing.Processor", b"bad")
                z.writestr("META-INF/versions/21/example/A.class", b"versioned")
                z.writestr("assets/shell.dex", b"resource")
            result = compiler_classpath(jar, root / "classes")
            self.assertEqual(b"exact class bytes", (result / "example/Nested$Class.class").read_bytes())
            self.assertEqual(1, len(list(result.rglob("*.class"))))
            self.assertFalse((result / "META-INF").exists())
            self.assertFalse((result / "assets").exists())

    def test_rejects_escape_from_classpath(self):
        import tempfile, zipfile
        from pathlib import Path
        from protect_raha import compiler_classpath
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            with zipfile.ZipFile(root / "tool.jar", "w") as z:
                z.writestr("../escape.class", b"bad")
            with self.assertRaisesRegex(RuntimeError, "Invalid compiler class path"):
                compiler_classpath(root / "tool.jar", root / "classes")
            self.assertFalse((root / "escape.class").exists())


class CompilerClasspathPreflightTests(unittest.TestCase):
    def test_missing_dependency_fails_before_javac(self):
        import tempfile, zipfile
        from pathlib import Path
        from protect_raha import compiler_classpath
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            with zipfile.ZipFile(root / "tool.jar", "w") as z:
                z.writestr("other.class", b"class")
            with self.assertRaisesRegex(RuntimeError, "classpath is incomplete: missing.class"):
                compiler_classpath(root / "tool.jar", root / "classes", ("missing.class",))

    def test_returns_absolute_classpath_with_spaces(self):
        import tempfile, zipfile
        from pathlib import Path
        from protect_raha import compiler_classpath
        with tempfile.TemporaryDirectory(prefix="compiler space ") as tmp:
            root = Path(tmp)
            with zipfile.ZipFile(root / "tool.jar", "w") as z:
                z.writestr("example/A.class", b"class")
            result = compiler_classpath(root / "tool.jar", root / "classes", ("example/A.class",))
            self.assertTrue(result.is_absolute())
            self.assertEqual(b"class", (result / "example/A.class").read_bytes())


class ProtectionAbiTests(unittest.TestCase):
    def test_shell_abis_follow_input_apk(self):
        import tempfile, zipfile
        from pathlib import Path
        from protect_raha import dpt_abi_options
        for abis, expected in [(["arm64-v8a"], ["-e", "arm,x86,x86_64"]),
                               (["armeabi-v7a", "arm64-v8a"], ["-e", "x86,x86_64"]),
                               (["armeabi-v7a", "arm64-v8a", "x86", "x86_64"], []),
                               ([], [])]:
            with tempfile.TemporaryDirectory() as tmp:
                apk = Path(tmp) / "input.apk"
                with zipfile.ZipFile(apk, "w") as z:
                    for abi in abis:
                        z.writestr(f"lib/{abi}/libtest.so", b"native")
                self.assertEqual(expected, dpt_abi_options(apk))
