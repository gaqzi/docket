module SessionMarkTest exposing (suite)

{-| The mark on the stack of a session that ended or was replaced: what it
reads, when it names a session as a button, what a press on that button does,
what the stack shows beside it, and that it comes and goes in a place of its
own.
-}

import Board exposing (Status(..))
import Expect exposing (Expectation)
import Fixtures exposing (Child(..), childrenAre)
import Html.Attributes
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "the mark of an ended or replaced session"
        [ marks
        , unmarked
        , following
        , beside
        , inPlace
        ]


type alias MarkRow =
    { name : String
    , sessions : List Board.Session
    , steps : List Main.Msg
    , want : List Child
    , buttons : Int
    }


marks : Test
marks =
    describe "on the stack of s1"
        (List.map markRow
            [ { name = "ended, on a stack docket started"
              , sessions = [ ended (startedByDocket "s1" [ card "c1" ]) ]
              , steps = []
              , want = [ Holds (Selector.exactText "ended") ]
              , buttons = 0
              }
            , { name = "ended, on a stack docket did not start"
              , sessions = [ ended (other "s1" [ answered "c1" ]) ]
              , steps = []
              , want = [ Holds (Selector.exactText "ended") ]
              , buttons = 0
              }
            , { name = "replaced by a tab no session on the page has reported from, as plain text"
              , sessions = [ replacedBy "tab-9" (startedByDocket "s1" [ card "c1" ]) ]
              , steps = []
              , want = [ Holds (Selector.exactText "replaced by tab-9") ]
              , buttons = 0
              }
            , { name = "replaced and also ended, which reads replaced only"
              , sessions = [ ended (replacedBy "tab-9" (startedByDocket "s1" [ card "c1" ])) ]
              , steps = []
              , want = [ Holds (Selector.exactText "replaced by tab-9") ]
              , buttons = 0
              }
            , { name = "replaced by a session docket started that has no thread, as plain text"
              , sessions = [ replacedBy "s2" (other "s1" [ answered "c1" ]), startedByDocket "s2" [] ]
              , steps = []
              , want = [ Holds (Selector.exactText "replaced by s2") ]
              , buttons = 0
              }
            , { name = "replaced by a session whose last thread docket has taken the Send of, as plain text"
              , sessions = [ replacedBy "s2" (other "s1" [ card "c1" ]), startedByDocket "s2" [ answered "c2" ] ]
              , steps = [ Main.SendPressed "s2", Main.ChangeReplied "page-1:1" (Sync.Landed 2) ]
              , want = [ Holds (Selector.exactText "replaced by s2") ]
              , buttons = 0
              }
            , { name = "replaced by a session docket did not start, with a card, as a button"
              , sessions = [ replacedBy "s2" (startedByDocket "s1" [ card "c1" ]), other "s2" [ card "c2" ] ]
              , steps = []
              , want = linked
              , buttons = 1
              }
            , { name = "replaced by a session with no stack, as plain text"
              , sessions = [ replacedBy "s2" (startedByDocket "s1" [ card "c1" ]), other "s2" [ sent "c2" ] ]
              , steps = []
              , want = [ Holds (Selector.exactText "replaced by s2") ]
              , buttons = 0
              }
            , { name = "replaced by a session the owner removed, shown as its Removed line, as plain text"
              , sessions = [ replacedBy "s2" (startedByDocket "s1" [ card "c1" ]), other "s2" [ card "c2" ] ]
              , steps = [ Main.RemovePressed "s2", Main.RemoveConfirmed "s2" ]
              , want = [ Holds (Selector.exactText "replaced by s2") ]
              , buttons = 0
              }
            ]
        )


linked : List Child
linked =
    [ Holds (Selector.exactText "replaced by "), Holds (dataPart "successor") ]


markRow : MarkRow -> Test
markRow row =
    test row.name <|
        \_ ->
            apply row.steps (loaded row.sessions)
                |> stackOf "s1"
                |> Query.find [ dataPart "session-mark" ]
                |> Expect.all
                    [ childrenAre row.want
                    , Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal row.buttons)
                    ]


unmarked : Test
unmarked =
    test "a session neither ended nor replaced has no mark, whether docket started it or not" <|
        \_ ->
            loaded [ startedByDocket "s1" [ card "c1" ], other "s2" [ card "c2" ] ]
                |> view
                |> Expect.all
                    [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                    , Query.findAll [ dataPart "session-mark" ] >> Query.count (Expect.equal 0)
                    ]


following : Test
following =
    describe "following the successor"
        [ test "its button reads the session and sends SuccessorPressed" <|
            \_ ->
                replacedOnC1
                    |> stackOf "s1"
                    |> Query.find [ Selector.tag "button", dataPart "successor" ]
                    |> Expect.all
                        [ Query.has [ Selector.exactText "s2" ]
                        , Event.simulate Event.click >> Event.expect (Main.SuccessorPressed "s2")
                        ]
        , test "each stack has the id the scroll goes by" <|
            \_ ->
                replacedOnC1
                    |> view
                    |> Expect.all
                        (List.map
                            (\session ->
                                Query.find [ Selector.id ("stack-" ++ session) ]
                                    >> Query.has [ dataPart "session", Selector.exactText session ]
                            )
                            [ "s1", "s2" ]
                        )
        , test "jumps to the successor's stack" <|
            \_ ->
                Main.stackToScroll (Main.SuccessorPressed "s2")
                    |> Expect.equal (Just ( "stack-s2", Main.Jump ))
        , test "leaves the owner in the field of c1 and posts nothing" <|
            \_ ->
                let
                    typing : Main.Model
                    typing =
                        apply [ Main.FieldFocused "c1" ] replacedOnC1
                in
                apply [ Main.SuccessorPressed "s2" ] typing
                    |> Expect.all
                        [ .focused >> Expect.equal (Just "c1")
                        , .typing >> Expect.equal (Just "c1")
                        , \_ -> Main.requestsFor typing (Main.SuccessorPressed "s2") |> Expect.equal []
                        ]
        ]


beside : Test
beside =
    describe "what a marked stack shows beside its mark"
        [ test "a replaced stack still draws its card c1 with its answer a" <|
            \_ ->
                let
                    base : Board.Card
                    base =
                        answered "c1"
                in
                loaded [ replacedBy "tab-9" (startedByDocket "s1" [ { base | answer = "a" } ]) ]
                    |> stackOf "s1"
                    |> Query.find [ Selector.id "card-c1" ]
                    |> Query.find [ Selector.class "chip-typed" ]
                    |> Query.has [ Selector.exactText " a ✓" ]
        , test "an ended stack shows ended and the land note together" <|
            \_ ->
                let
                    base : Board.Session
                    base =
                        ended (startedByDocket "s1" [ card "c1" ])
                in
                loaded [ { base | landNote = Just "restart failed: rex could not open the tab" } ]
                    |> stackOf "s1"
                    |> Expect.all
                        [ Query.find [ dataPart "session-mark" ] >> Query.has [ Selector.exactText "ended" ]
                        , Query.find [ dataPart "landing" ] >> Query.has [ Selector.exactText "restart failed: rex could not open the tab" ]
                        ]
        ]


inPlace : Test
inPlace =
    describe "coming or going ahead of the card c4 the owner types in, adds and removes no part of the stack"
        (List.map
            (\( name, before, after ) ->
                test name <|
                    \_ ->
                        let
                            typing : Main.Model
                            typing =
                                apply [ Main.FieldFocused "c4" ] (loaded [ before ])
                        in
                        ( typing, apply [ Main.BoardChanged Nothing (boardOf 2 [ after ]) ] typing )
                            |> Expect.all
                                [ Tuple.first >> stackParts before
                                , Tuple.second >> stackParts after
                                ]
            )
            [ ( "coming on a stack docket started", startedByDocket "s1" [ card "c4" ], ended (startedByDocket "s1" [ card "c4" ]) )
            , ( "going from a stack docket started", ended (startedByDocket "s1" [ card "c4" ]), startedByDocket "s1" [ card "c4" ] )
            , ( "coming on a stack docket did not start", other "s1" [ card "c4" ], ended (other "s1" [ card "c4" ]) )
            , ( "going from a stack docket did not start", ended (other "s1" [ card "c4" ]), other "s1" [ card "c4" ] )
            ]
        )


{-| The parts of s1's stack as the session has them: the mark's place is ahead
of the source, empty when there is no mark.
-}
stackParts : Board.Session -> Main.Model -> Expectation
stackParts session =
    let
        started : List Child
        started =
            if session.firstPrompt == Nothing then
                []

            else
                [ Holds (dataPart "started") ]

        mark : Child
        mark =
            if session.ended then
                Holds (dataPart "session-mark")

            else
                Empty
    in
    stackOf "s1"
        >> Expect.all
            [ Query.has [ Selector.id "card-c4" ]
            , childrenAre
                (Holds (Selector.class "shead")
                    :: started
                    ++ [ Empty
                       , mark
                       , Holds (dataPart "source")
                       , Holds (dataPiece "send")
                       , Holds (dataPart "remove")
                       ]
                )
            ]



-- THE PAGE


startedByDocket : String -> List Board.Card -> Board.Session
startedByDocket name cards =
    { session = name, project = "/work/docket", cards = cards, waiting = Nothing, firstPrompt = Just "fix it", landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


other : String -> List Board.Card -> Board.Session
other name cards =
    let
        session : Board.Session
        session =
            startedByDocket name cards
    in
    { session | firstPrompt = Nothing }


ended : Board.Session -> Board.Session
ended session =
    { session | ended = True }


replacedBy : String -> Board.Session -> Board.Session
replacedBy successor session =
    { session | replacedBy = Just successor }


card : String -> Board.Card
card cardId =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = cardId }


answered : String -> Board.Card
answered cardId =
    let
        base : Board.Card
        base =
            card cardId
    in
    { base | status = Answered, answer = "8080" }


sent : String -> Board.Card
sent cardId =
    let
        base : Board.Card
        base =
            answered cardId
    in
    { base | status = Sent }


replacedOnC1 : Main.Model
replacedOnC1 =
    loaded [ replacedBy "s2" (other "s1" [ card "c1" ]), other "s2" [ card "c2" ] ]


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }


loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)) ] Fixtures.fresh


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


stackOf : String -> Main.Model -> Query.Single Main.Msg
stackOf session =
    view
        >> Query.find
            [ dataPiece "stack"
            , Selector.containing [ dataPart "session", Selector.exactText session ]
            ]


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
