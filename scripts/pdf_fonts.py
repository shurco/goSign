"""Build the TTF files of the page of signatures from the WOFF2 subsets of the web app.

Usage: python3 -I scripts/pdf_fonts.py <directory of the woff2 files> <directory of the ttf files>
Needs fonttools and brotli. The versions and the SHA-256 of the results are in THIRD_PARTY_NOTICES.md.
"""
import sys, tempfile, os
from fontTools.merge import Merger
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont



def russian_letters(font):
    """Sofia Sans draws the Bulgarian letters by default and the Russian ones only for a text marked as Russian
    (the "locl" feature of GSUB). The PDF has no such mark, so the map of characters takes the Russian glyphs."""
    gsub, forms = font["GSUB"].table, {}
    for script in gsub.ScriptList.ScriptRecord:
        for language in script.Script.LangSysRecord:
            if script.ScriptTag != "cyrl" or language.LangSysTag != "RUS ":
                continue
            for index in language.LangSys.FeatureIndex:
                feature = gsub.FeatureList.FeatureRecord[index]
                if feature.FeatureTag != "locl":
                    continue
                for lookup in feature.Feature.LookupListIndex:
                    for part in gsub.LookupList.Lookup[lookup].SubTable:
                        forms.update(getattr(part, "ExtSubTable", part).mapping)
    for table in font["cmap"].tables:
        table.cmap = {code: forms.get(glyph, glyph) for code, glyph in table.cmap.items()}
    return len(forms)


source, target = sys.argv[1], sys.argv[2]
for prefix, weight, name in [
    ("golos-text", 400, "GolosText-Regular"),
    ("golos-text", 500, "GolosText-Medium"),
    ("sofia-sans-extra-condensed", 800, "SofiaSansExtraCondensed-ExtraBold"),
]:
    with tempfile.TemporaryDirectory() as work:
        parts, replaced = [], 0
        for subset in ("latin", "latin-ext", "cyrillic"):
            font = TTFont(os.path.join(source, f"{prefix}-{subset}.woff2"), recalcTimestamp=False)
            font = instantiateVariableFont(font, {"wght": weight})
            if "GSUB" in font:
                replaced += russian_letters(font)
            # gopdf reads only the outlines, the widths and the map of characters.
            for table in ("GDEF", "GPOS", "GSUB", "STAT", "HVAR", "MVAR", "gasp", "prep", "fpgm", "cvt ", "DSIG"):
                if table in font:
                    del font[table]
            font["glyf"].removeHinting()
            font.flavor = None
            parts.append(os.path.join(work, f"{subset}.ttf"))
            font.save(parts[-1])
        # Golos Text draws the Russian letters by default.
        assert replaced or prefix != "sofia-sans-extra-condensed", "no Russian letters found"
        merged = Merger().merge(parts)
        merged.recalcTimestamp = False
        # The merger writes the current time: take the one of the source, so that the same input gives the same file.
        merged["head"].created = merged["head"].modified = TTFont(parts[0])["head"].created
        merged["name"].setName(name, 6, 3, 1, 0x409)  # every weight came with the name of the regular one
        merged.save(os.path.join(target, f"{name}.ttf"))
