module ThreadsFixtures exposing (answeredC1, appliedTo, boardAt, cardNamed, changed, decodedFrom, focusOf, keyListOf, keycapOf, loaded, onWork, planning, runningLoaded, sentC1, session, sessionIn, shownThen, startBoardOf, threeCards, typed, typingOf, unit, unitOf, viewAfter, viewingSessions, withBoard, workUnit)

import Board exposing (Status(..))
import Fixtures exposing (card, emptyBoard, emptySession, emptyUnit)
import Json.Decode as Decode
import Main
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector, exactText)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPiece)
import Threads


onWork : Main.Model
onWork =
    Main.init { flags | view = "work" } |> Tuple.first


withBoard : Main.Model
withBoard =
    update (TestPage.boardLoaded { emptyBoard | seq = 1, sessions = [ session [ card ] ] }) (Main.init { flags | page = "page-1" } |> Tuple.first)


{-| The model after a changes reply at seq 4 holding these sessions.
-}
changed : List Board.Session -> Main.Model -> Main.Model
changed sessions m =
    update (TestPage.boardChanged { emptyBoard | seq = 4, prefixes = [ "dk" ], units = [ unit ], sessions = sessions }) m


typed : String -> String -> Main.Model
typed cardId text =
    update (Main.ThreadsMsg (Threads.TypedChanged cardId text)) withBoard


keycapOf : String -> Selector
keycapOf label =
    Selector.all [ dataPiece "keycap", exactText label ]


{-| A board at seq 1 with s1's unit and s2's two open threads, and these
sessions running.
-}
runningLoaded : List Board.Running -> Main.Msg
runningLoaded running =
    TestPage.boardLoaded
        { emptyBoard
            | units = [ unitOf "dk-1" "docket" "s1" "Docket dispatch" ]
            , running = running
            , sessions = [ sessionIn "s2" "/w/docket" [ card, { card | id = "c2" } ] ]
        }


planning : Board.Running
planning =
    let
        running : Board.Running
        running =
            Fixtures.running "s2"
    in
    { running | name = "Plan the backlog" }


workUnit : String -> Board.Unit
workUnit unitId =
    { emptyUnit
        | unit = unitId
        , project = "/work/p"
        , standing = "working"
        , why = "a why"
        , session = ""
    }


viewingSessions : List Board.Session -> Query.Single Main.Msg
viewingSessions sessions =
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) (Main.init { flags | view = "board" } |> Tuple.first)
        |> viewing


unitOf : String -> String -> String -> String -> Board.Unit
unitOf id project sessionId name =
    let
        u : Board.Unit
        u =
            workUnit id
    in
    { u | project = project, session = sessionId, sessionName = name }


unit : Board.Unit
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


session : List Board.Card -> Board.Session
session cards =
    sessionIn "s1" "/work/p" cards


sessionIn : String -> String -> List Board.Card -> Board.Session
sessionIn id project cards =
    { emptySession | session = id, project = project, cards = cards, waiting = Nothing }


{-| The page decoded from what this one saves.
-}
decodedFrom : Main.Model -> Main.Model
decodedFrom m =
    Main.encodeModel m
        |> Decode.decodeValue Main.modelDecoder
        |> Result.withDefault TestPage.fresh


boardAt : Int -> List Board.Session -> Main.Msg
boardAt seq sessions =
    TestPage.boardLoaded { emptyBoard | seq = seq, sessions = sessions }


answeredC1 : Board.Card
answeredC1 =
    { card | id = "c1", status = Answered, answer = "8080" }


sentC1 : Board.Card
sentC1 =
    { answeredC1 | status = Sent }


{-| s1 holds c1 and c2 in /work/shop, s3 holds c3 in /work/blog.
-}
threeCards : List Board.Card
threeCards =
    [ { card | id = "c1" }
    , { card | id = "c2", question = "Which title?" }
    , { card | id = "c3", question = "Keep the flag?" }
    ]


cardNamed : String -> Board.Card
cardNamed cardId =
    { card | id = cardId }


appliedTo : List Main.Msg -> Main.Model
appliedTo msgs =
    apply msgs withBoard


focusOf : Main.Model -> Maybe String
focusOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


typingOf : Main.Model -> Maybe String
typingOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "typing" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


shownThen : List Board.Session -> List Board.Session -> Main.Model
shownThen first later =
    List.foldl
        (\( seq, sessions ) m ->
            update (TestPage.boardLoaded { emptyBoard | seq = seq, sessions = sessions }) m
        )
        TestPage.fresh
        [ ( 1, first ), ( 2, later ) ]


startBoardOf : List Board.Session -> Main.Model
startBoardOf sessions =
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) TestPage.fresh


viewAfter : List Main.Msg -> Query.Single Main.Msg
viewAfter msgs =
    apply msgs TestPage.fresh
        |> viewing


loaded : List Board.Session -> Main.Model -> Main.Model
loaded sessions m =
    update (TestPage.boardLoaded { emptyBoard | seq = 2, sessions = sessions }) m


keyListOf : Main.Model -> Result Decode.Error Bool
keyListOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "keyList" Decode.bool)
