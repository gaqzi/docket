module Fixtures exposing (Child(..), board, card, cardWithDetail, childrenAre, closable, connection, countReads, emptyBacklog, emptyBoard, emptyDetail, emptyItem, emptyProject, emptyRunning, emptySession, emptyUnit, filedPage, fresh, keyDown, keyUp, onBox, phone, running, sameRequests, session, storageWrite, unitIn)

import Api
import Backlog
import Board exposing (Status(..))
import Expect
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, id)


{-| What the shell says of the connection record at a page's start: nothing
kept, and a page from docket through its worker.
-}
connection : { kept : Maybe String, at : Int, how : String, served : String }
connection =
    { kept = Nothing, at = 1798207140000, how = "navigate", served = "worker" }


fresh : Main.Model
fresh =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Nothing, touch = False, connection = connection } |> Tuple.first


{-| The page as fresh, open on a phone.
-}
phone : Main.Model
phone =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Nothing, touch = True, connection = connection } |> Tuple.first


{-| The message the drawn page's box sends for an event, an error when it sends
none.
-}
onBox : String -> ( String, Encode.Value ) -> Main.Model -> Result String Main.Msg
onBox box event model =
    Main.view model
        |> Query.fromHtml
        |> Query.find [ id box ]
        |> Event.simulate event
        |> Event.toResult


keyDown : String -> Bool -> ( String, Encode.Value )
keyDown key shift =
    Event.custom "keydown" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool shift ) ])


keyUp : String -> ( String, Encode.Value )
keyUp key =
    Event.custom "keyup" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool False ) ])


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


{-| The page in the record that filing a report from this model would store, null
when none is stored. The report box is given a text so that there is a report to
file; the page does not carry the box.
-}
filedPage : Main.Scroll -> Main.Model -> Encode.Value
filedPage scroll model =
    let
        box : Maybe Main.Reporter
        box =
            (Main.update Main.ReportOpened model |> Tuple.first).reporter
                |> Maybe.map (\reporter -> { reporter | text = "filed" })
    in
    Main.reportStoreFor { model | reporter = box } (Main.ReportScrolled scroll)
        |> List.head
        |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "page" ] Decode.string) >> Result.toMaybe)
        |> Maybe.andThen (Decode.decodeString Decode.value >> Result.toMaybe)
        |> Maybe.withDefault Encode.null


{-| A stack's count part: its figure, then its label "answered".
-}
countReads : String -> Query.Single msg -> Expect.Expectation
countReads figure =
    Query.children []
        >> Expect.all
            [ Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-part" "figure"), exactText figure ]
            , Query.index 1 >> Query.has [ attribute (Html.Attributes.attribute "data-part" "label"), exactText "answered" ]
            ]


{-| Storage after one write, done as the page's shell does it.
-}
storageWrite : Encode.Value -> List Encode.Value -> List Encode.Value
storageWrite value held =
    let
        same : String -> Encode.Value -> Bool
        same id entry =
            idOf entry == id
    in
    case
        ( Decode.decodeValue (Decode.field "add" Decode.value) value
        , Decode.decodeValue (Decode.field "replace" Decode.value) value
        , Decode.decodeValue (Decode.field "remove" Decode.string) value
        )
    of
        ( Ok added, _, _ ) ->
            held ++ [ added ]

        ( _, Ok replacement, _ ) ->
            List.map
                (\entry ->
                    if same (idOf replacement) entry then
                        replacement

                    else
                        entry
                )
                held

        ( _, _, Ok id ) ->
            List.filter (not << same id) held

        _ ->
            held


idOf : Encode.Value -> String
idOf =
    Decode.decodeValue (Decode.field "id" Decode.string) >> Result.withDefault ""


{-| What one child of a list on the page is: the empty text node of a slot
that holds nothing, or a node the selector finds something in.
-}
type Child
    = Empty
    | Holds Selector


childrenAre : List Child -> Query.Single msg -> Expect.Expectation
childrenAre want =
    Query.children []
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\index child -> Query.index index >> childIs child) want
            )


childIs : Child -> Query.Single msg -> Expect.Expectation
childIs child =
    case child of
        Empty ->
            Expect.all
                [ Query.has [ exactText "" ]
                , Query.children [] >> Query.count (Expect.equal 0)
                ]

        Holds selector ->
            Query.has [ selector ]


{-| The requests with each body as its text, as == takes {} for any JSON object.
-}
sameRequests : List Api.Request -> List Api.Request -> Expect.Expectation
sameRequests want got =
    let
        spelled : Api.Request -> ( String, String, ( List ( String, String ), Maybe String, Maybe Float ) )
        spelled request =
            ( request.method, request.url, ( request.headers, Maybe.map (Encode.encode 0) request.body, request.timeout ) )
    in
    List.map spelled got
        |> Expect.equal (List.map spelled want)
