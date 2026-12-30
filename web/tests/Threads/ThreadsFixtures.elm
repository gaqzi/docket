module Threads.ThreadsFixtures exposing (answeredC1, appliedTo, boardAt, cardNamed, changed, decodedFrom, focusOf, keyListOf, keycapOf, loaded, onWork, planning, runningLoaded, sentC1, session, sessionIn, shownThen, startBoardOf, threeCards, typed, typingOf, unit, unitOf, viewAfter, viewingSessions, withBoard, workUnit)

import Fixtures exposing (card, emptyBoard, emptySession, emptyUnit)
import Json.Decode as Decode
import Main
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector, exactText)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPiece)
import Threads.Threads as Threads


onWork : Page.Model
onWork =
    Main.init { flags | view = "work" } |> Tuple.first


withBoard : Page.Model
withBoard =
    update (TestPage.boardLoaded { emptyBoard | seq = 1, sessions = [ session [ card ] ] }) (Main.init { flags | page = "page-1" } |> Tuple.first)


{-| The model after a changes reply at seq 4 holding these sessions.
-}
changed : List Snapshot.Session -> Page.Model -> Page.Model
changed sessions m =
    update (TestPage.boardChanged { emptyBoard | seq = 4, prefixes = [ "dk" ], units = [ unit ], sessions = sessions }) m


typed : String -> String -> Page.Model
typed cardId text =
    update (Page.ThreadsMsg (Threads.TypedChanged cardId text)) withBoard


keycapOf : String -> Selector
keycapOf label =
    Selector.all [ dataPiece "keycap", exactText label ]


{-| A snapshot at seq 1 with s1's unit and s2's two open threads, and these
sessions running.
-}
runningLoaded : List Snapshot.Running -> Page.Msg
runningLoaded running =
    TestPage.boardLoaded
        { emptyBoard
            | units = [ unitOf "dk-1" "docket" "s1" "Docket dispatch" ]
            , running = running
            , sessions = [ sessionIn "s2" "/w/docket" [ card, { card | id = "c2" } ] ]
        }


planning : Snapshot.Running
planning =
    let
        running : Snapshot.Running
        running =
            Fixtures.running "s2"
    in
    { running | name = "Plan the backlog" }


workUnit : String -> Snapshot.Unit
workUnit unitId =
    { emptyUnit
        | unit = unitId
        , project = "/work/p"
        , standing = "working"
        , why = "a why"
        , session = ""
    }


viewingSessions : List Snapshot.Session -> Query.Single Page.Msg
viewingSessions sessions =
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) (Main.init { flags | view = "board" } |> Tuple.first)
        |> viewing


unitOf : String -> String -> String -> String -> Snapshot.Unit
unitOf id project sessionId name =
    let
        u : Snapshot.Unit
        u =
            workUnit id
    in
    { u | project = project, session = sessionId, sessionName = name }


unit : Snapshot.Unit
unit =
    { emptyUnit
        | unit = "dk-9"
        , project = "docket"
        , title = "Style guide"
        , standing = "working"
        , step = "review round 2"
        , waitingOn = ""
        , until = ""
        , stopped = False
    }


session : List Snapshot.Card -> Snapshot.Session
session cards =
    sessionIn "s1" "/work/p" cards


sessionIn : String -> String -> List Snapshot.Card -> Snapshot.Session
sessionIn id project cards =
    { emptySession | session = id, project = project, cards = cards, waiting = Nothing }


{-| The page decoded from what this one saves.
-}
decodedFrom : Page.Model -> Page.Model
decodedFrom m =
    Page.encodeModel m
        |> Decode.decodeValue Page.modelDecoder
        |> Result.withDefault TestPage.fresh


boardAt : Int -> List Snapshot.Session -> Page.Msg
boardAt seq sessions =
    TestPage.boardLoaded { emptyBoard | seq = seq, sessions = sessions }


answeredC1 : Snapshot.Card
answeredC1 =
    { unbriefed | id = "c1", status = Answered, answer = "8080" }


sentC1 : Snapshot.Card
sentC1 =
    { answeredC1 | status = Sent }


{-| s1 holds c1 and c2 in /work/shop, s3 holds c3 in /work/blog.
-}
threeCards : List Snapshot.Card
threeCards =
    [ { card | id = "c1" }
    , { card | id = "c2", question = "Which title?" }
    , { card | id = "c3", question = "Keep the flag?" }
    ]


cardNamed : String -> Snapshot.Card
cardNamed cardId =
    { unbriefed | id = cardId }


{-| The fixtures' card with no briefing, which would be a stop of its own.
-}
unbriefed : Snapshot.Card
unbriefed =
    { card | briefingDoc = [] }


appliedTo : List Page.Msg -> Page.Model
appliedTo msgs =
    apply msgs withBoard


focusOf : Page.Model -> Maybe String
focusOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


typingOf : Page.Model -> Maybe String
typingOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "typing" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


shownThen : List Snapshot.Session -> List Snapshot.Session -> Page.Model
shownThen first later =
    List.foldl
        (\( seq, sessions ) m ->
            update (TestPage.boardLoaded { emptyBoard | seq = seq, sessions = sessions }) m
        )
        TestPage.fresh
        [ ( 1, first ), ( 2, later ) ]


startBoardOf : List Snapshot.Session -> Page.Model
startBoardOf sessions =
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) TestPage.fresh


viewAfter : List Page.Msg -> Query.Single Page.Msg
viewAfter msgs =
    apply msgs TestPage.fresh
        |> viewing


loaded : List Snapshot.Session -> Page.Model -> Page.Model
loaded sessions m =
    update (TestPage.boardLoaded { emptyBoard | seq = 2, sessions = sessions }) m


keyListOf : Page.Model -> Result Decode.Error Bool
keyListOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "keyList" Decode.bool)
