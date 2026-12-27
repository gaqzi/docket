module Fixtures exposing (board, card, cardWithDetail, closable, emptyBacklog, emptyBoard, emptyDetail, emptyItem, emptyProject, emptyRunning, emptySession, emptyUnit, running, session, unitIn)

import Backlog
import Board exposing (Status(..))
import RichText


card : Board.Card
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
    }


cardWithDetail : Board.Card
cardWithDetail =
    { card | details = [ { emptyDetail | title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747." } ] }


emptyDetail : Board.Detail
emptyDetail =
    { title = "Today"
    , body = "We use 4747."
    , bodyDoc = RichText.fromText "We use 4747."
    , option = Nothing
    }


emptySession : Board.Session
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


emptyRunning : Board.Running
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


emptyUnit : Board.Unit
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


emptyBoard : Board.Board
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
    , feed = []
    , reports = []
    }


emptyBacklog : Backlog.Backlog
emptyBacklog =
    { seq = 0
    , workspace = ""
    , projects = []
    , reportBeads = []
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


session : List Board.Card -> Board.Session
session cards =
    { emptySession | session = "s1", project = "/work/p", cards = cards }


{-| A session docket started in /work/docket, landed, whose tab can be closed.
-}
closable : String -> List Board.Card -> Board.Session
closable name cards =
    { emptySession | session = name, project = "/work/docket", cards = cards, firstPrompt = Just "fix it", landNote = Just "landed", closable = True }


{-| A running session: idle in project "docket" with docket on, and no name.
-}
running : String -> Board.Running
running id =
    { emptyRunning | session = id, name = "", project = "docket", status = "idle", docket = "on", takesMessages = False }


{-| A working unit of this id in this project, recorded by this session.
-}
unitIn : String -> String -> String -> Board.Unit
unitIn project sessionId id =
    { emptyUnit | unit = id, project = project, standing = "working", why = "a why", session = sessionId }


board : Board.Board
board =
    { emptyBoard | seq = 1, sessions = [ session [ cardWithDetail ] ] }
