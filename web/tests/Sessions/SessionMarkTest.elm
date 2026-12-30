module Sessions.SessionMarkTest exposing (suite)

{-| The mark on the stack of a session that ended or was replaced: what it
reads, when it names a session as a button, what a press on that button does,
what the stack shows beside it, and that it comes and goes in a place of its
own.
-}

import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard, emptySession)
import Kit.Scroll as Scroll
import Main
import Page.Page as Page
import Sessions.Removing as Removing
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, viewing)
import TestQuery exposing (Child(..), childrenAre, dataPart, dataPiece)
import Threads.Threads as Threads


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
    , sessions : List Snapshot.Session
    , steps : List Page.Msg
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
              , steps = [ Page.ThreadsMsg (Threads.SendPressed "s2"), TestPage.replyLanded "page-1:1" 2 ]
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
              , steps = [ Page.RemovingMsg (Removing.RemovePressed "s2"), Page.RemovingMsg (Removing.RemoveConfirmed "s2") ]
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
                |> viewing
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
                        , Event.simulate Event.click >> Event.expect (Page.ThreadsMsg (Threads.SuccessorPressed "s2"))
                        ]
        , test "each stack has the id the scroll goes by" <|
            \_ ->
                replacedOnC1
                    |> viewing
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
                TestPage.stackToScroll (Page.ThreadsMsg (Threads.SuccessorPressed "s2"))
                    |> Expect.equal (Just ( "stack-s2", Scroll.Jump ))
        , test "leaves the owner in the field of c1 and posts nothing" <|
            \_ ->
                let
                    typing : Page.Model
                    typing =
                        apply [ Page.ThreadsMsg (Threads.FieldFocused "c1") ] replacedOnC1
                in
                apply [ Page.ThreadsMsg (Threads.SuccessorPressed "s2") ] typing
                    |> Expect.all
                        [ TestPage.focusedThread >> Expect.equal (Just "c1")
                        , .threads >> .typing >> Expect.equal (Just "c1")
                        , \_ -> Main.requestsFor typing (Page.ThreadsMsg (Threads.SuccessorPressed "s2")) |> Expect.equal []
                        ]
        ]


beside : Test
beside =
    describe "what a marked stack shows beside its mark"
        [ test "a replaced stack still draws its card c1 with its answer a" <|
            \_ ->
                let
                    base : Snapshot.Card
                    base =
                        answered "c1"
                in
                loaded [ replacedBy "tab-9" (startedByDocket "s1" [ { base | answer = "a" } ]) ]
                    |> stackOf "s1"
                    |> Query.find [ Selector.id "card-c1" ]
                    |> Query.find [ Selector.class "typed-answer" ]
                    |> Query.has [ Selector.exactText " a ✓" ]
        , test "an ended stack shows ended and the land note together" <|
            \_ ->
                let
                    base : Snapshot.Session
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
                            typing : Page.Model
                            typing =
                                apply [ Page.ThreadsMsg (Threads.FieldFocused "c4") ] (loaded [ before ])
                        in
                        ( typing, apply [ TestPage.boardChanged (boardOf 2 [ after ]) ] typing )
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


{-| The elements of s1's stack as the session has them: the mark's place is
ahead of the source, empty when there is no mark.
-}
stackParts : Snapshot.Session -> Page.Model -> Expectation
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
                       , Empty
                       , Holds (dataPart "source")
                       , Holds (dataPiece "send")
                       , Holds (dataPart "remove")
                       ]
                )
            ]



-- THE PAGE


startedByDocket : String -> List Snapshot.Card -> Snapshot.Session
startedByDocket name cards =
    { emptySession | session = name, project = "/work/docket", cards = cards, firstPrompt = Just "fix it" }


other : String -> List Snapshot.Card -> Snapshot.Session
other name cards =
    let
        session : Snapshot.Session
        session =
            startedByDocket name cards
    in
    { session | firstPrompt = Nothing }


ended : Snapshot.Session -> Snapshot.Session
ended session =
    { session | ended = True }


replacedBy : String -> Snapshot.Session -> Snapshot.Session
replacedBy successor session =
    { session | replacedBy = Just successor }


card : String -> Snapshot.Card
card cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId }


answered : String -> Snapshot.Card
answered cardId =
    let
        base : Snapshot.Card
        base =
            card cardId
    in
    { base | status = Answered, answer = "8080" }


sent : String -> Snapshot.Card
sent cardId =
    let
        base : Snapshot.Card
        base =
            answered cardId
    in
    { base | status = Sent }


replacedOnC1 : Page.Model
replacedOnC1 =
    loaded [ replacedBy "s2" (other "s1" [ card "c1" ]), other "s2" [ card "c2" ] ]


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }


loaded : List Snapshot.Session -> Page.Model
loaded sessions =
    apply [ TestPage.boardLoaded (boardOf 1 sessions) ] TestPage.fresh


stackOf : String -> Page.Model -> Query.Single Page.Msg
stackOf session =
    viewing
        >> Query.find
            [ dataPiece "stack"
            , Selector.containing [ dataPart "session", Selector.exactText session ]
            ]
