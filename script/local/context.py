"""What script/context prints of an area, after its decisions and rules.

The areas are those of .beads/workflow-project-areas.json. A subject, an area
with `belongs`, is printed with what belongs there, its folders, its words and
what it may use; a side with its folders, if it has any yet. Without a subject
every area is listed, to pick from. An area that another named one loads is left
out.
"""

import json
import os
import re

AREAS = os.path.join(".beads", "workflow-project-areas.json")
DOES_NOT_FIT = (
    "A thing that no area has a place for, or no word for, is a find, and worth as much as the change you"
    " came for. Do not bend it to the nearest word, and do not go on moving code around it. Put it to the"
    " owner: the thing, the word you suggest with one sentence, the area that would own it, and the nearest"
    " word there is. Go on with what does not depend on the answer. Name each find in the bead's closing comment."
)


def first_sentence(path):
    with open(path, encoding="utf-8") as elm_file:
        text = elm_file.read()
    found = re.match(r"(?:port )?module .*?\n\n\{-\|(.*?)-\}", text, re.S)
    words = " ".join(found[1].split()) if found else ""
    return re.split(r"(?<=\.) (?=[A-Z])", words)[0] if words else "(says nothing)"


def files_under(folder, ending):
    return sorted(
        os.path.join(at, name)
        for at, _, names in os.walk(folder)
        for name in names
        if name.endswith(ending)
    )


def module_lines(area):
    lines = []
    for folder in area["dirs"]:
        if folder.startswith("web/src/"):
            lines += [f"  - {path}: {first_sentence(path)}" for path in files_under(folder, ".elm")]
        lines += [f"  - {path}" for path in files_under(folder, ".css")]
    return lines


def word_lines(areas, borrows):
    owned = {word: (name, says) for name, area in areas.items() for word, says in area.get("owns", {}).items()}
    return [f"  - {word} ({owned[word][0]}): {owned[word][1]}" for word in borrows]


def subject_lines(areas, name, server_line, modules):
    """The section of a subject; `modules` are the lines that stand for its modules."""
    area = areas[name]
    lines = ["", f"━━ Area: {name}", "", f"  {area['about']}", "", f"  Belongs here: {area['belongs']}", "  Does not:"]
    for other, what in area["not_here"].items():
        lines += [f"  - {each}: {other}" for each in ([what] if isinstance(what, str) else what)]
    lines += ["", f"  Folders: {', '.join(area['dirs'])}"]
    if server_line and not any(d.startswith("internal/") for d in area["dirs"]):
        lines.append("  On the server it has no folder of its own yet: docs/packages.md says where its code stands.")
    lines += ["", "  Words it owns:"] + [f"  - {word}: {says}" for word, says in area["owns"].items()]
    lines += ["", "  Words it borrows:"] + word_lines(areas, area["borrows"])
    may_use = ", ".join(area["may_use"]) or "no other area"
    lines += ["", f"  On the page it may use: {may_use}. What it needs of any other area it asks for as an effect."]
    for part, may in area.get("within", {}).items():
        lines.append(f"  Inside it, {part} may use: {', '.join(may) or 'none of the others'}")
    return lines + modules


def side_lines(name, area):
    lines = ["", f"━━ Side: {name}", "", f"  {area['about']}"]
    if area["dirs"]:
        lines.append(f"  Folders: {', '.join(area['dirs'])}")
    if name == "server":
        lines.append("  What each package is for: docs/packages.md")
    return lines


def list_lines(areas):
    def rows(wanted):
        return [f"  - {name}: {area.get('about', '')}" for name, area in areas.items() if wanted in area]

    return [
        "", "━━ Areas", "",
        "  What it is about (pick one, or two)", *rows("belongs"), "",
        "  Where it changes (pick each)", *rows("side"), "",
        "  Then: script/context --area <about>,<where>",
    ]


def context_after(bead_id, names):
    try:
        with open(AREAS, encoding="utf-8") as areas_file:
            areas = json.load(areas_file)["areas"]
    except (OSError, ValueError, KeyError, TypeError):
        areas = None
    if not isinstance(areas, dict):
        # script/context has already said that it cannot read the file.
        return
    loaded = {other for name in names for other in areas[name].get("loads", [])}
    asked = [name for name in areas if name in names and name not in loaded]
    subjects = [name for name in asked if "belongs" in areas[name]]
    sides = [name for name in asked if "side" in areas[name]]
    lines = []
    for name in subjects:
        if bead_id is None:
            modules = ["  Its modules:", *module_lines(areas[name])]
        else:
            modules = [f"  Its modules, one line each: script/context --area {name},ui"]
        lines += subject_lines(areas, name, "server" in names, modules)
    if subjects and not sides:
        lines += ["", "  Which side does it change? Label it ui, server, session-mod or harness too: their decisions are printed only then."]
    for name in sides:
        lines += side_lines(name, areas[name])
    if not subjects:
        lines += list_lines(areas)
    lines += ["", "━━ When something does not fit", "", f"  {DOES_NOT_FIT}"]
    print("\n".join(lines))
