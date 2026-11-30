# /// script
# requires-python = ">=3.11"
# dependencies = ["reportlab==4.4.10"]
# ///
"""Generate the customer pharmacy guide and blank results from the reader corpus."""
import csv
import hashlib
import json
from pathlib import Path
from xml.sax.saxutils import escape

import reportlab
from reportlab.lib import colors
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.platypus import SimpleDocTemplate, Paragraph, Spacer, PageBreak, KeepTogether

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "apps/shell/content/docs/pharmacy.json"
OUTPUT = SOURCE.parent / "downloads"
OUTPUT.mkdir(exist_ok=True)
data = json.loads(SOURCE.read_text())
font_dir = Path(reportlab.__file__).parent / "fonts"
pdfmetrics.registerFont(TTFont("Vera", str(font_dir / "Vera.ttf")))
pdfmetrics.registerFont(TTFont("VeraBold", str(font_dir / "VeraBd.ttf")))
pdfmetrics.registerFontFamily("Vera", normal="Vera", bold="VeraBold", italic="Vera", boldItalic="VeraBold")
styles = getSampleStyleSheet()
for style in styles.byName.values():
    style.fontName = "Vera"
styles["Title"].fontName = styles["Heading1"].fontName = styles["Heading2"].fontName = "VeraBold"
styles["BodyText"].fontSize = 9
styles["BodyText"].leading = 14
styles["BodyText"].spaceAfter = 8
styles.add(ParagraphStyle("Meta", fontName="Vera", fontSize=8, leading=12, textColor=colors.HexColor("#526174"), spaceAfter=10))
story = []
def paragraph(text, style="BodyText"):
    return Paragraph(escape(str(text)), styles[style])
def footer(canvas, doc):
    canvas.saveState()
    canvas.setFont("Vera", 8)
    canvas.setFillColor(colors.HexColor("#526174"))
    canvas.drawString(42, 28, f"Helivanta | Pharmacy | {data['version']}")
    canvas.drawRightString(A4[0] - 42, 28, str(doc.page))
    canvas.restoreState()

story += [Spacer(1, 80), paragraph("Helivanta", "Title"), paragraph("Pharmacy domain and manual test guide", "Title"), Spacer(1, 20), paragraph(f"Content version {data['version']} | Reviewed 30 November 2026", "Meta"), paragraph("For signed-in customers and authorised testers. Includes hospital-owned and independent pharmacy workflows, known limits, expected results and 79 manual test procedures."), paragraph("Documentation is not evidence of live availability or acceptance. All test procedures start NOT RUN. Use synthetic QA records, confirm current account/outlet authority and agree any operational changes before testing."), paragraph("This customer edition contains no private deployment inventory, credentials or patient records. Downloaded copies remain the responsibility of their authorised recipient."), PageBreak(), paragraph("Contents", "Heading1")]
for article in data["articles"]:
    story.append(Paragraph(f'<link href="#article-{article["slug"]}">{escape(article["title"])}</link>', styles["BodyText"]))
story += [paragraph("Manual test cases", "Heading2")]
for case in data["cases"]:
    story.append(Paragraph(f'<link href="#case-{case["id"]}">{case["id"]} - {escape(case["title"])}</link>', styles["BodyText"]))
for article in data["articles"]:
    story += [PageBreak(), Paragraph(f'<a name="article-{article["slug"]}"/>{escape(article["title"])}', styles["Heading1"]), paragraph(article["summary"]), paragraph(f"Reviewed {article['reviewedOn']} | {article['jurisdiction']} | {', '.join(article['models'])}", "Meta")]
    for section in article["sections"]:
        story.append(KeepTogether([paragraph(section["title"], "Heading2"), paragraph(section["paragraphs"][0])]))
        story += [paragraph(text) for text in section["paragraphs"][1:]]
for case in data["cases"]:
    story += [PageBreak(), Paragraph(f'<a name="case-{case["id"]}"/>{case["id"]} - {escape(case["title"])}', styles["Heading1"]), paragraph(f"{case['area']} | {case['model']} | Actor: {case['actor']}", "Meta"), paragraph("Result: NOT RUN. Record the actual result and evidence separately.")]
    for title, value in [("Prerequisites", case["prerequisites"]), ("Execution and gate", case["execution"] + ". " + case["gate"])]:
        story += [paragraph(title, "Heading2"), paragraph(value)]
    story += [paragraph("Steps", "Heading2")]
    story += [paragraph(f"{i}. {step}") for i, step in enumerate(case["steps"], 1)]
    for title, key in [("Expected screen", "expectedScreen"), ("Expected effects", "expectedEffects"), ("Adverse check", "adverseCheck")]:
        story += [paragraph(title, "Heading2"), paragraph(case[key])]
pdf = OUTPUT / "pharmacy-guide.pdf"
SimpleDocTemplate(str(pdf), pagesize=A4, rightMargin=42, leftMargin=42, topMargin=42, bottomMargin=46, title="Helivanta Pharmacy Domain and Test Guide", author="Helivanta", invariant=1).build(story, onFirstPage=footer, onLaterPages=footer)
with (OUTPUT / "pharmacy-results.csv").open("w", newline="") as stream:
    writer = csv.writer(stream)
    writer.writerow(["Content version", "Case ID", "Title", "Ownership model", "Workflow", "Actor", "Status", "Actual result", "Evidence reference", "Tester", "Tested at", "Notes"])
    for case in data["cases"]:
        writer.writerow([data["version"], case["id"], case["title"], case["model"], case["area"], case["actor"], "NOT RUN", "", "", "", "", ""])
manifest = {"version": data["version"], "sourceSha256": hashlib.sha256(SOURCE.read_bytes()).hexdigest(), "files": {}}
for name, media in [("pharmacy-guide.pdf", "application/pdf"), ("pharmacy-results.csv", "text/csv; charset=utf-8")]:
    value = (OUTPUT / name).read_bytes()
    manifest["files"][name] = {"sha256": hashlib.sha256(value).hexdigest(), "bytes": len(value), "mediaType": media}
(OUTPUT / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
print(f"Generated {len(data['articles'])} articles and {len(data['cases'])} NOT RUN cases")
