"""Probe python-dateutil for the rows of docs/features.json.

Run in a virtual environment with the version named in docs/features.json:

    python3 -m venv .venv && .venv/bin/pip install python-dateutil==4.0.0
    .venv/bin/python -I tools/features/probe/probe.py

Each line names a probe and shows OK with the result or ERR with the error.
See README.md for how each row maps to a probe.
"""
import datetime as dtmod
import io
import warnings
from datetime import datetime

from dateutil import easter, parser, relativedelta, tz
from dateutil.rrule import *  # noqa: F401,F403

def t(name, f):
    try: r = f(); print(f"{name}: OK {r}")
    except Exception as e: print(f"{name}: ERR {type(e).__name__}: {e}")
D=datetime(2027,1,1,9)
t("secondly", lambda: list(rrulestr("FREQ=SECONDLY;COUNT=2",dtstart=D)))
t("bysetpos", lambda: list(rrulestr("FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=2",dtstart=D)))
t("byweekno", lambda: list(rrulestr("FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO;COUNT=1",dtstart=D)))
t("wkst", lambda: list(rrulestr("FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU",dtstart=datetime(1997,8,5,9))))
t("byeaster", lambda: list(rrulestr("FREQ=YEARLY;BYEASTER=0;COUNT=1",dtstart=D)))
t("bysecond60 parse", lambda: str(rrulestr("FREQ=MINUTELY;BYSECOND=60;COUNT=1", dtstart=D)))
t("bysecond60", lambda: list(rrulestr("FREQ=MINUTELY;BYSECOND=60;COUNT=1", dtstart=D)))
t("count+until", lambda: list(rrulestr("FREQ=DAILY;COUNT=2;UNTIL=20270105T000000",dtstart=D)))
t("byweekno+monthly", lambda: list(rrulestr("FREQ=MONTHLY;BYWEEKNO=2;COUNT=1",dtstart=D)))
t("bymonthday+weekly", lambda: list(rrulestr("FREQ=WEEKLY;BYMONTHDAY=3;COUNT=1",dtstart=D)))
t("byday ordinal weekly", lambda: list(rrulestr("FREQ=WEEKLY;BYDAY=1MO;COUNT=1",dtstart=D)))
t("lowercase", lambda: list(rrulestr("freq=daily;count=1",dtstart=D)))
t("x-name part", lambda: list(rrulestr("FREQ=DAILY;COUNT=1;X-FOO=1",dtstart=D)))
t("folded", lambda: list(rrulestr("DTSTART:20270101T090000\r\nRRULE:FREQ=DAILY;\r\n COUNT=2", unfold=True)))
t("tzid", lambda: list(rrulestr("DTSTART;TZID=America/New_York:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1")))
t("tzid windows", lambda: list(rrulestr("DTSTART;TZID=Eastern Standard Time:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1", tzids={"Eastern Standard Time": tz.gettz("America/New_York")})))
t("tzids", lambda: list(rrulestr("DTSTART;TZID=XZone:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1", tzids={"XZone": tz.gettz("America/New_York")})))
t("ignoretz", lambda: list(rrulestr("DTSTART;TZID=America/New_York:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1",ignoretz=True)))
t("multi rrule", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=2\nRRULE:FREQ=WEEKLY;BYDAY=FR;COUNT=2")))
t("exrule", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=5\nEXRULE:FREQ=DAILY;INTERVAL=2;COUNT=3")))
t("rdate DATE", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=DATE:20270110")))
t("rdate PERIOD", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=PERIOD:20270110T090000/PT1H")))
t("dtstart DATE", lambda: list(rrulestr("DTSTART;VALUE=DATE:20270101\nRRULE:FREQ=DAILY;COUNT=1;BYHOUR=9")))
t("ignored param", lambda: list(rrulestr("DTSTART;X-FOO=1:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1")))
r=rrule(DAILY,count=10,dtstart=D,cache=True)
t("count()", lambda: r.count())
t("contains", lambda: datetime(2027,1,3,9) in r)
t("xafter", lambda: list(r.xafter(datetime(2027,1,2), count=3)))
t("replace", lambda: str(r.replace(count=2)))
t("getitem", lambda: r[3])
t("str", lambda: str(r))
t("set str", lambda: str(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=2\nEXDATE:20270102T090000",forceset=True)))
NY=tz.gettz("America/New_York")
t("dst gap daily", lambda: [(d.isoformat(), d.astimezone(tz.UTC).isoformat()) for d in rrule(DAILY, count=2, dtstart=datetime(2027, 3, 13, 2, 30, tzinfo=NY))])
t("dst hourly", lambda: [(d.isoformat(), d.astimezone(tz.UTC).isoformat()) for d in rrule(HOURLY, count=3, dtstart=datetime(2027, 3, 14, 1, 0, tzinfo=NY))])
t("feb30 monthly", lambda: list(rrulestr("FREQ=MONTHLY;BYMONTHDAY=30;COUNT=2",dtstart=D)))
t("year0", lambda: datetime(0, 1, 1))
t("rscale skip", lambda: list(rrulestr("RSCALE=GREGORIAN;FREQ=MONTHLY;SKIP=FORWARD;COUNT=2",dtstart=datetime(2027,1,31))))
t("until DATE vs DT", lambda: list(rrulestr("FREQ=DAILY;UNTIL=20270103",dtstart=D)))
t("interval 0", lambda: list(rrulestr("FREQ=DAILY;INTERVAL=0;COUNT=1",dtstart=D)))
t("between", lambda: r.between(datetime(2027,1,2),datetime(2027,1,4)))
t("quoted tzid", lambda: list(rrulestr('DTSTART;TZID="America/New_York":20270101T090000\nRRULE:FREQ=DAILY;COUNT=1')))
t("exdate DATE", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=2\nEXDATE;VALUE=DATE:20270102")))
t("crlf only", lambda: list(rrulestr("DTSTART:20270101T090000\r\nRRULE:FREQ=DAILY;COUNT=2")))
t("rruleset str", lambda: str(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;COUNT=2", forceset=True))[:40])
t("minyear", lambda: dtmod.MINYEAR)
def count_until_warns():
    with warnings.catch_warnings(record=True) as w:
        warnings.simplefilter("always")
        list(rrulestr("FREQ=DAILY;COUNT=2;UNTIL=20270105T000000", dtstart=D))
        return [str(x.category.__name__) for x in w]
t("count+until warning", count_until_warns)
t("relativedelta", lambda: datetime(2027, 1, 31) + relativedelta.relativedelta(months=1))
t("tz helpers", lambda: [hasattr(tz, x) for x in ("datetime_exists", "datetime_ambiguous", "resolve_imaginary")])
t("easter methods", lambda: [easter.easter(2027, m) for m in (1, 2, 3)])
t("parser", lambda: parser.parse("Jan 5 2027 9am"))
t("all frequencies", lambda: [len(list(rrule(f, count=2, dtstart=D))) for f in (YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY, SECONDLY)])
t("interval until", lambda: list(rrulestr("FREQ=DAILY;INTERVAL=2;UNTIL=20270105T090000", dtstart=D)))
t("until floating vs UTC", lambda: list(rrulestr("DTSTART:20270101T090000\nRRULE:FREQ=DAILY;UNTIL=20270103T000000Z")))
t("until UTC vs floating", lambda: list(rrulestr("DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY;UNTIL=20270103T000000")))
t("date dtstart exdate DATE", lambda: list(rrulestr("DTSTART;VALUE=DATE:20270101\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20270102")))
t("date dtstart rdate DATE", lambda: list(rrulestr("DTSTART;VALUE=DATE:20270101\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=DATE:20270110")))
VTZ = """BEGIN:VTIMEZONE
TZID:Custom/Zone
BEGIN:STANDARD
DTSTART:19701101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:19700308T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU
END:DAYLIGHT
END:VTIMEZONE
"""
t("vtimezone", lambda: list(rrulestr("DTSTART;TZID=Custom/Zone:20270701T090000\nRRULE:FREQ=DAILY;COUNT=1", tzids={"Custom/Zone": tz.tzical(io.StringIO(VTZ)).get("Custom/Zone")})))
