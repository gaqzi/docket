module Fixtures exposing (board, card, cardWithDetail, closable, emptyBacklog, emptyBoard, emptyDetail, emptyItem, emptyProject, emptyRunning, emptySession, emptyUnit, running, schedulerRun, session, unitIn)

import Kit.RichText as RichText
import State.Snapshot as Snapshot exposing (Status(..))
import State.Snapshot.Backlog as Backlog
import Time


card : Snapshot.Card
card =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story; the docs carry on"
    , briefingDoc = RichText.fromText "the server story; the docs carry on"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = Open
    , answer = ""
    , kind = ""
    , follows = Nothing
    , topic = ""
    }


cardWithDetail : Snapshot.Card
cardWithDetail =
    { card | details = [ { emptyDetail | title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747." } ] }


emptyDetail : Snapshot.Detail
emptyDetail =
    { title = "Today"
    , body = "We use 4747."
    , bodyDoc = RichText.fromText "We use 4747."
    , option = Nothing
    }


emptySession : Snapshot.Session
emptySession =
    { session = "s1"
    , project = "/work/p"
    , cards = []
    , waiting = Nothing
    , firstPrompt = Nothing
    , landing = False
    , landNote = Nothing
    , closable = False
    , removed = False
    , ended = False
    , replacedBy = Nothing
    , idleSince = Nothing
    , name = Nothing
    , lastPrompt = Nothing
    , lastMessageDoc = []
    , scheduledFor = Nothing
    , messages = []
    }


emptyRunning : Snapshot.Running
emptyRunning =
    { session = "s1"
    , formerly = []
    , name = ""
    , project = "docket"
    , status = "idle"
    , waitingFor = ""
    , docket = "on"
    , takesMessages = False
    }


emptyUnit : Snapshot.Unit
emptyUnit =
    { unit = "dk-1"
    , project = "/work/p"
    , title = "A title"
    , standing = "working"
    , step = "a step"
    , waitingOn = ""
    , until = ""
    , why = ""
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


emptyBoard : Snapshot.Snapshot
emptyBoard =
    { seq = 1
    , home = ""
    , prefixes = []
    , units = []
    , running = []
    , sessions = []
    , undo = Nothing
    , notifications = Nothing
    , schedulerOn = False
    , schedulerRuns = []
    , schedulerNext = Nothing
    , schedulerSlots = Nothing
    , feed = []
    , reports = []
    }


{-| A run that started at 10:00 UTC on 25 December 2026 and is working.
-}
schedulerRun : String -> Snapshot.Run
schedulerRun epic =
    { epic = epic, title = "", startedAt = Just (Time.millisToPosix 1798192800000), standing = "working", flag = Nothing }


emptyBacklog : Backlog.Backlog
emptyBacklog =
    { seq = 0
    , workspace = ""
    , projects = []
    , reportBeads = []
    , holding = Nothing
    }


emptyProject : Backlog.Project
emptyProject =
    { project = "/w/alpha"
    , name = "alpha"
    , startAs = Nothing
    , beads = []
    , error = Nothing
    , readyError = Nothing
    }


emptyItem : Backlog.Item
emptyItem =
    { id = "al-1"
    , title = "Fix the login"
    , status = "open"
    , priority = 1
    , kind = "task"
    , parent = Nothing
    , labels = []
    , ready = False
    }


session : List Snapshot.Card -> Snapshot.Session
session cards =
    { emptySession | session = "s1", project = "/work/p", cards = cards }


{-| A session docket started in /work/docket, landed, whose tab can be closed.
-}
closable : String -> List Snapshot.Card -> Snapshot.Session
closable name cards =
    { emptySession | session = name, project = "/work/docket", cards = cards, firstPrompt = Just "fix it", landNote = Just "landed", closable = True }


{-| A running session: idle in project "docket" with docket on, and no name.
-}
running : String -> Snapshot.Running
running id =
    { emptyRunning | session = id, name = "", project = "docket", status = "idle", docket = "on", takesMessages = False }


{-| A working unit of this id in this project, recorded by this session.
-}
unitIn : String -> String -> String -> Snapshot.Unit
unitIn project sessionId id =
    { emptyUnit | unit = id, project = project, standing = "working", why = "a why", session = sessionId }


board : Snapshot.Snapshot
board =
    { emptyBoard | seq = 1, sessions = [ session [ cardWithDetail ] ] }
