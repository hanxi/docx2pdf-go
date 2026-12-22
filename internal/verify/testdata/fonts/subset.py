"""Rebuild the verification font from the upstream binary listed in README.md."""

import hashlib
from pathlib import Path
import sys

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

here = Path(__file__).resolve().parent
source = Path(sys.argv[1])
expected = "990c807e79c25662a5a9ecf7f971baeb2bf2eab9a559e5ecf15cdfdb8561d21f"
if hashlib.sha256(source.read_bytes()).hexdigest() != expected:
    raise SystemExit("Unexpected Noto Sans CJK SC binary. See README.md for the pinned version.")

font = TTFont(source, recalcTimestamp=False)
options = subset.Options()
options.name_IDs = [0, 1, 2, 3, 4, 5, 6, 13, 14]
options.layout_features = []
options.notdef_outline = True
subsetter = subset.Subsetter(options=options)
for path in sorted(here.parents[1].glob("*.go")):
    subsetter.populate(text=path.read_text(encoding="utf-8"))
subsetter.subset(font)
instantiateVariableFont(font, {"wght": 400}, inplace=True)

names = {1: "Verify CJK", 3: "Verify CJK Regular", 4: "Verify CJK Regular", 6: "VerifyCJK-Regular"}
for record in font["name"].names:
    if record.nameID in names:
        record.string = names[record.nameID].encode(record.getEncoding())
font.save(here / "VerifyCJK-Regular.ttf")
