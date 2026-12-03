"""Run Google's v1.1.3 tests as an external client, then switch only go.mod."""
import json
import subprocess
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parent
module = "github.com/google/btree"
with tempfile.TemporaryDirectory() as tmp:
    client = Path(tmp)

    def go(*args):
        subprocess.run(["go", *args], cwd=client, check=True)

    go("mod", "init", "example.org/client")
    go("mod", "edit", f"-require={module}@v1.1.3")
    info = json.loads(subprocess.check_output(["go", "mod", "download", "-json", module], cwd=client))
    original = Path(info["Dir"])
    for name in ("btree_generic.go", "LICENSE"):
        if (original / name).read_bytes() != (root / "internal/reference" / name).read_bytes():
            raise ValueError(f"{name} differs from upstream")
    for src in original.glob("*_test.go"):
        code = src.read_text().replace("package btree\n", f'package client\n\nimport . "{module}"\n', 1)
        (client / src.name).write_text(code)
    (client / "conversion_test.go").write_text('''package client
import ("testing"; "os"; "encoding/gob"; "reflect"; b "github.com/google/btree")
func TestWireCompatibility(t *testing.T) {
    if reflect.TypeOf(b.Int(0)).PkgPath() != "github.com/google/btree" { t.Fatal("changed wire type") }
    gob.Register(b.Int(0))
    const path = "fixture.gob"
    f, err := os.Open(path)
    if os.IsNotExist(err) {
        f, err = os.Create(path); if err != nil { t.Fatal(err) }; defer f.Close()
        var value any = b.Int(42); if err := gob.NewEncoder(f).Encode(&value); err != nil { t.Fatal(err) }; return
    }
    if err != nil { t.Fatal(err) }; defer f.Close(); var decoded any
    if err := gob.NewDecoder(f).Decode(&decoded); err != nil || decoded != b.Int(42) { t.Fatal(decoded, err) }
}
func TestTypeConversion(t *testing.T) {
    legacy := b.New(8)
    generic := (*b.BTreeG[b.Item])(legacy)
    a := b.NewOrderedG[uint64](3)
    cache := map[b.BTreeG[uint64]]bool{*a: true}
    if !cache[*a] || cache[*a.Clone()] { t.Fatal("tree value identity") }
    a.ReplaceOrInsert(1); cache[*a] = true; a.ReplaceOrInsert(2)
    if cache[*a] { t.Fatal("populated map key aliased after insertion") }
    generic.ReplaceOrInsert(b.Int(4))
    if (*b.BTree)(generic).Min() != b.Int(4) { t.Fatal("conversion lost key") }
}
''')
    # Example names refer to imported types, not to types declared by the client.
    go("test", "-vet=off", "-count=1", "./...")
    go("mod", "edit", f"-replace={module}={root}")
    go("test", "-vet=off", "-count=1", "./...")
