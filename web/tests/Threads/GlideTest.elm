module Threads.GlideTest exposing (suite)

import Expect
import Fixtures
import Json.Decode as Decode
import Kit.Scroll exposing (Motion(..))
import Main
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import TestPage exposing (apply)
import Threads.Threads as Threads


suite : Test
suite =
    describe "the scroll to a card"
        [ describe "docket glides when it moves the owner, and jumps when the owner moves"
            (List.map scrollRow
                [ { name = "a clicked option glides to the next card"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "an option picked by key glides to the next card"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked park glides to the next card"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.LaterPressed "c1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a park by key glides to the next card"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.ParkKeyed "c1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked Use glides to the next card"
                  , before = typedOnC1 "Yes, later"
                  , msg = Page.ThreadsMsg (Threads.TypedUsed "c1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "Enter in the field glides to the next card"
                  , before = typedOnC1 "Yes, later"
                  , msg = Page.ThreadsMsg (Threads.TypedKeyed "c1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "an undo glides back to the card it reopens"
                  , before = answeredC1
                  , msg = Page.ThreadsMsg Threads.UndoKeyed
                  , want = Just ( "c1", Glide )
                  }
                , { name = "a move by key jumps to its card"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.CardMoved "c2")
                  , want = Just ( "c2", Jump )
                  }
                , { name = "a detail opened by a click jumps to its card"
                  , before = detailOnC1
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , want = Just ( "c1", Jump )
                  }
                , { name = "a detail closed by a click scrolls nowhere"
                  , before = openedOnC1
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" False)
                  , want = Nothing
                  }
                , { name = "a detail drawn open, which the model already held open, scrolls nowhere"
                  , before = openedOnC1
                  , msg = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
                  , want = Nothing
                  }
                , { name = "details opened by key jump to their card"
                  , before = detailOnC1
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , want = Just ( "c1", Jump )
                  }
                , { name = "details closed by key scroll nowhere"
                  , before = openedOnC1
                  , msg = Page.ThreadsMsg (Threads.DetailsKeyed "c1")
                  , want = Nothing
                  }
                , { name = "an option's details opened by key jump to their card"
                  , before = detailOnC1
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090")
                  , want = Just ( "c1", Jump )
                  }
                , { name = "an option's details closed by key scroll nowhere"
                  , before = apply [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090") ] detailOnC1
                  , msg = Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090")
                  , want = Nothing
                  }
                , { name = "the loaded board an answer's scroll waited for glides to the focused card"
                  , before = answeredC1
                  , msg = TestPage.boardLoaded boardAfterAnswer
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the changed board an answer's scroll waited for glides to the focused card"
                  , before = answeredC1
                  , msg = TestPage.boardChanged boardAfterAnswer
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the board an answer's scroll waited for glides to the card the owner has since moved to"
                  , before = apply [ Page.ThreadsMsg (Threads.CardMoved "c3") ] answeredC1
                  , msg = TestPage.boardChanged boardAfterAnswer
                  , want = Just ( "c3", Glide )
                  }
                , { name = "an answer on a card a pending Send has locked scrolls nowhere"
                  , before = lockedC1
                  , msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090")
                  , want = Nothing
                  }
                , { name = "a blank typed answer scrolls nowhere"
                  , before = typedOnC1 "   "
                  , msg = Page.ThreadsMsg (Threads.TypedKeyed "c1")
                  , want = Nothing
                  }
                , { name = "an undo with nothing to undo scrolls nowhere"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg Threads.UndoKeyed
                  , want = Nothing
                  }
                , { name = "a board with no scroll pending scrolls nowhere"
                  , before = focusedOnC1
                  , msg = TestPage.boardChanged boardAfterAnswer
                  , want = Nothing
                  }
                , { name = "a card that only takes focus scrolls nowhere"
                  , before = focusedOnC1
                  , msg = Page.ThreadsMsg (Threads.CardFocused "c2")
                  , want = Nothing
                  }
                , { name = "a file opened at a line scrolls to no card"
                  , before = focusedOnC1
                  , msg = Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" (Just 3))
                  , want = Nothing
                  }
                , { name = "a restored report that holds a detail open scrolls to no card"
                  , before = detailOnC1
                  , msg = Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 300 }, model = Just openedOnC1 })
                  , want = Nothing
                  }
                , { name = "a clicked Send that moves on glides to the next stack's card"
                  , before = onFinishedStack
                  , msg = Page.ThreadsMsg (Threads.SendPressed "s1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a Send by key that moves on glides to the next stack's card"
                  , before = onFinishedStack
                  , msg = Page.ThreadsMsg (Threads.SendKeyed "s1")
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a clicked Send that leaves the active card scrolls nowhere"
                  , before = onOtherStack
                  , msg = Page.ThreadsMsg (Threads.SendPressed "s1")
                  , want = Nothing
                  }
                , { name = "a Send by key that leaves the active card scrolls nowhere"
                  , before = onOpenCardOfStackToSend
                  , msg = Page.ThreadsMsg (Threads.SendKeyed "s1")
                  , want = Nothing
                  }
                , { name = "the board shown after a Send that moved on glides to the new card"
                  , before = apply [ Page.ThreadsMsg (Threads.SendKeyed "s1") ] onFinishedStack
                  , msg = TestPage.boardChanged boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the board shown after a Send that left the active card scrolls nowhere"
                  , before = apply [ Page.ThreadsMsg (Threads.SendPressed "s1") ] onOtherStack
                  , msg = TestPage.boardChanged boardAfterSend
                  , want = Nothing
                  }
                , { name = "a board that still holds the sent card after a Send that moved on scrolls nowhere"
                  , before = apply [ Page.ThreadsMsg (Threads.SendKeyed "s1") ] onFinishedStack
                  , msg = TestPage.boardChanged boardBeforeSend
                  , want = Nothing
                  }
                , { name = "the board without the sent card glides to the new card, also after one that still held it"
                  , before = apply [ Page.ThreadsMsg (Threads.SendKeyed "s1"), TestPage.boardChanged boardBeforeSend ] onFinishedStack
                  , msg = TestPage.boardChanged boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a model saved and read back after a Send still glides on the board without the sent card"
                  , before = apply [ TestPage.boardChanged boardBeforeSend ] (savedAndRead (apply [ Page.ThreadsMsg (Threads.SendKeyed "s1") ] onFinishedStack))
                  , msg = TestPage.boardChanged boardAfterSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "the next board after a refused Send glides to the new card, though it still holds the card"
                  , before = apply [ Page.ThreadsMsg (Threads.SendKeyed "s1"), refusedSend ] onFinishedStack
                  , msg = TestPage.boardChanged boardBeforeSend
                  , want = Just ( "c2", Glide )
                  }
                , { name = "a refused Send does not hold back the scroll of a later answer"
                  , before = apply [ Page.ThreadsMsg (Threads.SendKeyed "s1"), refusedSend, Page.ThreadsMsg (Threads.OptionKeyed "c2" "8080") ] onFinishedStack
                  , msg = TestPage.boardChanged boardBeforeSend
                  , want = Just ( "c4", Glide )
                  }
                , { name = "a Send that leaves the active card does not hold back a pending answer's scroll"
                  , before = apply [ Page.ThreadsMsg (Threads.OptionKeyed "c2" "8080"), Page.ThreadsMsg (Threads.SendKeyed "s1") ] (onStacks [ answered "c1" ] "c2")
                  , msg = TestPage.boardChanged boardBeforeSend
                  , want = Just ( "c4", Glide )
                  }
                ]
            )
        , test "the measured glide changes nothing in the model and is not kept in the history" <|
            \_ ->
                let
                    after : Page.Model
                    after =
                        apply [ Page.ThreadsMsg (Threads.GlideMeasured "c2" (Just 412)) ] answeredC1
                in
                ( Page.encodeModel after, Page.messages after )
                    |> Expect.equal ( Page.encodeModel answeredC1, Page.messages answeredC1 )
        , test "a glide measured for the focused card is sent to the browser" <|
            \_ ->
                Main.update (Page.ThreadsMsg (Threads.GlideMeasured "c2" (Just 412))) answeredC1
                    |> Tuple.second
                    |> Expect.notEqual Cmd.none
        , test "a glide measured for a card focus has since left is not sent" <|
            \_ ->
                Main.update (Page.ThreadsMsg (Threads.GlideMeasured "c2" (Just 412))) (apply [ Page.ThreadsMsg (Threads.CardMoved "c1") ] answeredC1)
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        ]


type alias ScrollRow =
    { name : String
    , before : Page.Model
    , msg : Page.Msg
    , want : Maybe ( String, Motion )
    }


scrollRow : ScrollRow -> Test
scrollRow { name, before, msg, want } =
    test name <|
        \_ ->
            TestPage.cardToScroll msg before
                |> Expect.equal want


boardOf : Int -> List Snapshot.Card -> Snapshot.Snapshot
boardOf seq cards =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board
    in
    { base | seq = seq, sessions = [ Fixtures.session cards ] }


{-| A card with no briefing, so that a Send goes to the card itself.
-}
card : String -> Snapshot.Card
card id =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = id, briefing = "", briefingDoc = [] }


answered : String -> Snapshot.Card
answered id =
    let
        base : Snapshot.Card
        base =
            card id
    in
    { base | status = Answered, answer = "8080" }


shown : List Snapshot.Card -> Page.Model
shown cards =
    apply [ TestPage.boardLoaded (boardOf 1 cards), Page.ThreadsMsg (Threads.CardFocused "c1") ] TestPage.fresh


focusedOnC1 : Page.Model
focusedOnC1 =
    shown [ card "c1", card "c2", card "c3" ]


typedOnC1 : String -> Page.Model
typedOnC1 text =
    apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" text) ] focusedOnC1


detailOnC1 : Page.Model
detailOnC1 =
    let
        base : Snapshot.Card
        base =
            Fixtures.cardWithDetail
    in
    shown [ { base | id = "c1" } ]


openedOnC1 : Page.Model
openedOnC1 =
    apply [ Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True) ] detailOnC1


{-| c1 has just been picked: focus is on c2 and a scroll waits for the snapshot.
-}
answeredC1 : Page.Model
answeredC1 =
    apply [ Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080") ] focusedOnC1


boardAfterAnswer : Snapshot.Snapshot
boardAfterAnswer =
    boardOf 2 [ answered "c1", card "c2", card "c3" ]


{-| s1's stack of c1, answered or sent, and in the first one the open c3,
above s2's open c2 and c4.
-}
twoStacks : Int -> List Snapshot.Card -> Snapshot.Snapshot
twoStacks seq first =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board

        second : Snapshot.Session
        second =
            Fixtures.session [ card "c2", card "c4" ]
    in
    { base | seq = seq, sessions = [ Fixtures.session first, { second | session = "s2" } ] }


onStacks : List Snapshot.Card -> String -> Page.Model
onStacks first focus =
    apply [ TestPage.boardLoaded (twoStacks 1 first), Page.ThreadsMsg (Threads.CardFocused focus) ] TestPage.fresh


onFinishedStack : Page.Model
onFinishedStack =
    onStacks [ answered "c1" ] "c1"


onOtherStack : Page.Model
onOtherStack =
    onStacks [ answered "c1" ] "c4"


onOpenCardOfStackToSend : Page.Model
onOpenCardOfStackToSend =
    onStacks [ answered "c1", card "c3" ] "c3"


{-| A snapshot that does not show the send of s1 yet.
-}
boardBeforeSend : Snapshot.Snapshot
boardBeforeSend =
    twoStacks 2 [ answered "c1" ]


boardAfterSend : Snapshot.Snapshot
boardAfterSend =
    let
        base : Snapshot.Card
        base =
            answered "c1"
    in
    twoStacks 3 [ { base | status = Sent } ]


{-| Docket's refusal of the first change the page queues.
-}
refusedSend : Page.Msg
refusedSend =
    TestPage.replyRefused "page-1:1" "nothing to send"


savedAndRead : Page.Model -> Page.Model
savedAndRead model =
    Decode.decodeValue Page.modelDecoder (Page.encodeModel model)
        |> Result.withDefault TestPage.fresh


lockedC1 : Page.Model
lockedC1 =
    apply [ Page.ThreadsMsg (Threads.SendPressed "s1") ] (shown [ answered "c1", card "c2" ])
