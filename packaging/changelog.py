#!/usr/bin/env python3
"""CHANGELOG.md, kept up to date by the release workflows.

  changelog.py notes 0.1.0-beta.4       prints that version's notes (or
                                        "Next release", before it has a name)
  changelog.py release 0.1.0-beta.4     misala.tv and its apps: the version in
                                        the table, and "Next release" gets its
                                        name and date
  changelog.py extension 0.1.19         the browser extension, in the table
"""
import datetime
import pathlib
import re
import sys

FILE = pathlib.Path(__file__).resolve().parent.parent / 'CHANGELOG.md'
NEXT = '## Next release'


def section(text, version):
    """The body under "## <version> (date)", or under "## Next release"."""
    for head in (rf'## {re.escape(version)}(?: \([^)]*\))?', NEXT):
        m = re.search(rf'^{head}\n(.*?)(?=^## |\Z)', text, re.M | re.S)
        if m:
            return m.group(1).strip()
    return ''


def table(text, parts, version):
    for part in parts:
        text, n = re.subn(rf'^(\| {re.escape(part)}[^|]*\| )[^|]*( \|)', rf'\g<1>{version}\2', text, flags=re.M)
        if n != 1:
            sys.exit(f'CHANGELOG.md: "{part}" is in the table {n} times, not once')
    return text


def main():
    if len(sys.argv) != 3 or sys.argv[1] not in ('notes', 'release', 'extension'):
        sys.exit(__doc__)
    what, version = sys.argv[1:]
    text = FILE.read_text()
    if what == 'notes':
        print(section(text, version))
        return
    if what == 'extension':
        text = table(text, ['Browser extension'], version)
    else:
        text = table(text, ['misala.tv (', 'Android TV app', 'Phone app'], version)
        if not re.search(rf'^## {re.escape(version)}( |$)', text, re.M):
            today = datetime.date.today().isoformat()
            text = re.sub(rf'^{NEXT}$', f'## {version} ({today})', text, count=1, flags=re.M)
    FILE.write_text(text)


main()
