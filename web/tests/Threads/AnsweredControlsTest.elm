module Threads.AnsweredControlsTest exposing (suite)

{-| An answered card shows its answer without the controls to change it, and
shows them again while the owner is on it. A press holds a card as it was drawn,
with or without them, until the mouse is released or a card key is used. That a
real browser delivers the click a change of height would swallow is in e2e/threads/focus.spec.ts.

The count of a stack drawn from the mockup snapshot is read here too, as this
file has that snapshot.

-}

import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures exposing (emptyBoard, emptyDetail, emptySession)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPlace, dataState)
import Threads.Press as Press
import Threads.Threads as Threads


suite : Test
suite =
    describe "an answered card's controls"
        [ mockupScenarios
        , whenShown
        , clicks
        , links
        , heldAsDrawn
        , answersUnderWay
        , heldWithout
        , undoMidPress
        , answeredElsewhere
        , typedAnswer
        , listening
        , savedPages
        ]


mockupScenarios : Test
mockupScenarios =
    describe "on the mockup board"
        [ test "invoice-flow's count holds the figure 1/3 and after it the label answered" <|
            \_ ->
                viewing (modelAfter [])
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "stack"), containing [ text "invoice-flow" ] ]
                    |> Query.find [ dataPart "count" ]
                    |> TestQuery.countReads "1/3"
        , test "with c2 focused, c1 shows its options, Round each line marked as picked, and no park button, answer field or Use button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> Expect.all
                        [ Query.find [ class "option-picked" ] >> Query.has [ text "Round each line (suggested) ✓" ]
                        , keepsPickedAnswer
                        , hasNoControls "c1"
                        ]
        , test "with c1 focused, it shows the park button, the answer field and the Use button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c1") ])
                    |> Expect.all [ keepsPickedAnswer, hasControls "c1" ]
        , test "with c1 focused and t pressed, it keeps the park button, the answer field and the Use button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.TypeKeyed "c1") ])
                    |> Expect.all [ hasPlace "typing", hasControls "c1" ]
        ]


whenShown : Test
whenShown =
    describe "which cards show them"
        [ test "before any card is focused, the picked c1 shows none" <|
            \_ ->
                cardIn "c1" (modelAfter [])
                    |> Expect.all [ keepsPickedAnswer, hasNoControls "c1" ]
        , test "the typed c4 shows none, and keeps its typed answer and options" <|
            \_ ->
                cardIn "c4" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> Expect.all
                        [ Query.find [ class "typed-answer" ] >> Query.has [ text "Five years of hand-written SQL ✓" ]
                        , hasTwoOptions
                        , hasNoControls "c4"
                        ]
        , test "the focused typed c4 shows them" <|
            \_ ->
                cardIn "c4" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c4") ])
                    |> hasControls "c4"
        , test "they go again once the focus leaves c1" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> hasNoControls "c1"
        , test "an open card that is not focused keeps them" <|
            \_ ->
                cardIn "c3" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> hasControls "c3"
        ]


clicks : Test
clicks =
    describe "a click"
        [ test "on the picked c1 without controls focuses it" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.CardFocused "c1"))
        , test "on the typed c4 without controls focuses it" <|
            \_ ->
                cardIn "c4" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.CardFocused "c4"))
        , test "on the focused c1 is not the card's to take" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c1") ])
                    |> takesNo Event.click
        , test "on the c1 being typed in is not the card's to take" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.TypeKeyed "c1") ])
                    |> takesNo Event.click
        , test "on an open card is not the card's to take" <|
            \_ ->
                cardIn "c3" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> takesNo Event.click
        , test "on an option of the unfocused c1 picks it" <|
            \_ ->
                otherOptionOfC1
                    |> Event.expect (Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"))
        , test "on that option goes no further, so the card cannot pull the focus back" <|
            \_ ->
                otherOptionOfC1
                    |> Event.expectStopPropagation
        ]


links : Test
links =
    describe "a link in an answered card without controls"
        [ test "to a bead opens it" <|
            \_ ->
                linkOfC1 "bead-link"
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "shop-7" "/home/ba/workspace/shop"))
        , test "to a bead goes no further, so the card takes neither focus nor change" <|
            \_ ->
                linkOfC1 "bead-link"
                    |> Event.expectStopPropagation
        , test "to a file opens it" <|
            \_ ->
                linkOfC1 "file-link"
                    |> Event.expect (Page.ModalsMsg (Modals.FileOpened "invoice-flow" "web/cart.go" Nothing))
        , test "to a file goes no further, so the card takes neither focus nor change" <|
            \_ ->
                linkOfC1 "file-link"
                    |> Event.expectStopPropagation
        ]


undoMidPress : Test
undoMidPress =
    describe "an undo landing during a press on the answered c1, drawn without controls"
        [ test "c1 is open and still shows none" <|
            \_ ->
                cardIn "c1" (modelAfter (undoing ++ undoLands))
                    |> Expect.all [ hasState "open", hasNoControls "c1", Query.has [ dataPart "unsent" ] ]
        , test "it shows them, without the line, once the press ends" <|
            \_ ->
                cardIn "c1" (modelAfter (undoing ++ undoLands ++ [ Page.PressMsg Press.PressEnded ]))
                    |> Expect.all [ hasControls "c1", Query.hasNot [ dataPart "unsent" ] ]
        ]


answeredElsewhere : Test
answeredElsewhere =
    describe "an answer from elsewhere landing during a recorded press"
        [ test "leaves the controls of an open card drawn with them" <|
            \_ ->
                cardIn "c3" (modelAfter answeredElsewhereMidPress)
                    |> Expect.all [ hasState "answered, picked", hasControls "c3" ]
        , test "they go when the press ends" <|
            \_ ->
                cardIn "c3" (modelAfter (answeredElsewhereMidPress ++ [ Page.PressMsg Press.PressEnded ]))
                    |> hasNoControls "c3"
        ]


typedAnswer : Test
typedAnswer =
    describe "the typed answer when a reply lands during a press"
        (List.map
            (\row ->
                test (row.name ++ ": the typed answer shows at once, and stays through a press the answer lands in") <|
                    \_ ->
                        cardIn "c2" (modelAfter (row.msgs ++ [ Page.PressMsg Press.PressStarted, landed 1, changed [ answered "c2" "maybe" ] ]))
                            |> Query.find [ class "typed-answer" ]
                            |> Query.has [ text "maybe ✓" ]
            )
            [ { name = "typed, by the Use button", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedUsed "c2") ] }
            , { name = "typed, by Enter", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedKeyed "c2") ] }
            ]
            ++ [ test "a typed answer changed to a pick elsewhere stays drawn while the button is down" <|
                    \_ ->
                        cardIn "c1" (modelAfter typedToPickedMidPress)
                            |> Expect.all
                                [ hasState "answered, picked"
                                , Query.find [ class "typed-answer" ] >> Query.has [ text "Round none ✓" ]
                                ]
               , test "that typed answer goes once the press ends" <|
                    \_ ->
                        cardIn "c1" (modelAfter (typedToPickedMidPress ++ [ Page.PressMsg Press.PressEnded ]))
                            |> Query.hasNot [ class "typed-answer" ]
               ]
        )


heldAsDrawn : Test
heldAsDrawn =
    describe "a focused answered card under a press that moves the focus away"
        [ test "keeps its controls, with neither the focused place nor keycaps, and takes no click" <|
            \_ ->
                cardIn "c1" (modelAfter pressedAway)
                    |> Expect.all
                        [ hasControls "c1"
                        , hasPlace "none"
                        , Query.hasNot [ attribute (Html.Attributes.attribute "data-piece" "keycap") ]
                        , takesNo Event.click
                        ]
        , test "loses them when the press ends" <|
            \_ ->
                cardIn "c1" (modelAfter (pressedAway ++ [ Page.PressMsg Press.PressEnded ]))
                    |> hasNoControls "c1"
        , test "gives none to another answered card the press focuses" <|
            \_ ->
                cardIn "c4" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c4") ])
                    |> Expect.all [ hasPlace "focused", hasNoControls "c4" ]
        ]


answersUnderWay : Test
answersUnderWay =
    describe "an answer on an open card, shown at once, before docket has it"
        (List.concatMap
            (\row ->
                [ test (row.name ++ ": the card shows it without controls") <|
                    \_ ->
                        cardIn "c2" (modelAfter row.msgs)
                            |> Expect.all [ hasState row.state, hasNoControls "c2" ]
                , test (row.name ++ ": its line stays when the answer lands during a press") <|
                    \_ ->
                        cardIn "c2" (modelAfter (row.msgs ++ [ Page.PressMsg Press.PressStarted, landed 1, changed [ answered "c2" row.answer ] ]))
                            |> Expect.all [ hasState row.state, hasNoControls "c2", Query.has [ dataPart "unsent" ] ]
                , test (row.name ++ ": the line goes when that press ends") <|
                    \_ ->
                        cardIn "c2" (modelAfter (row.msgs ++ [ Page.PressMsg Press.PressStarted, landed 1, changed [ answered "c2" row.answer ], Page.PressMsg Press.PressEnded ]))
                            |> Query.hasNot [ dataPart "unsent" ]
                ]
            )
            [ { name = "picked by its button", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080") ], answer = "8080", state = "answered, picked" }
            , { name = "picked by a key", msgs = [ Page.ThreadsMsg (Threads.OptionKeyed "c2" "8080") ], answer = "8080", state = "answered, picked" }
            , { name = "typed, by the Use button", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedUsed "c2") ], answer = "maybe", state = "answered, typed" }
            , { name = "typed, by Enter", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedKeyed "c2") ], answer = "maybe", state = "answered, typed" }
            ]
            ++ [ test "a parked card answered by its option shows it without controls" <|
                    \_ ->
                        cardIn "c1"
                            (modelAfter
                                [ changed [ parked "c1" ]
                                , Page.ThreadsMsg (Threads.CardFocused "c1")
                                , Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round each line")
                                ]
                            )
                            |> Expect.all [ hasState "answered, picked", hasTwoOptions, hasNoControls "c1" ]
               ]
        )


heldWithout : Test
heldWithout =
    describe "an answered card drawn without controls"
        [ test "gets none from a press after its pick is changed, though that answer is under way" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"), Page.PressMsg Press.PressStarted ])
                    |> hasNoControls "c1"
        , test "gets none when the changed pick lands during the press" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"), Page.PressMsg Press.PressStarted, changed [ answered "c1" "Round the total" ] ])
                    |> hasNoControls "c1"
        , test "gets none from a press while its park is under way" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.PressMsg Press.PressStarted ])
                    |> hasNoControls "c1"
        , test "is folded before that park lands, and stays so through the press" <|
            \_ ->
                cardIn "c1" (modelAfter parkLandsMidPress)
                    |> Expect.all [ hasState "parked", isFolded ]
        , test "starts a press from its own mousedown of the primary button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> Event.simulate (mousedown 0)
                    |> Event.expect (Page.PressMsg Press.PressStarted)
        , test "starts none from the middle button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> takesNo (mousedown 1)
        , test "starts none from the right button" <|
            \_ ->
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> takesNo (mousedown 2)
        , test "an open card starts none from its own mousedown" <|
            \_ ->
                cardIn "c3" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
                    |> takesNo (mousedown 0)
        , test "is focused but still has none when the press focuses it" <|
            \_ ->
                cardIn "c1" (modelAfter pressedOnto)
                    |> Expect.all [ hasPlace "focused", hasNoControls "c1" ]
        , test "has them once that press ends" <|
            \_ ->
                cardIn "c1" (modelAfter (pressedOnto ++ [ Page.PressMsg Press.PressEnded ]))
                    |> hasControls "c1"
        ]


listening : Test
listening =
    describe "what the page listens for"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter row.msgs
                            |> TestPage.pressesHeard
                            |> Expect.equal { start = row.start, release = row.release }
            )
            [ { name = "no press on a board with answered cards and nothing focused", msgs = [], start = False, release = False }
            , { name = "a press while a picked card is focused", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c1") ], start = True, release = False }
            , { name = "a press while a typed card is focused", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c4") ], start = True, release = False }
            , { name = "no press once the focus moves to an open card", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.CardFocused "c3") ], start = False, release = False }
            , { name = "a press while a button's answer is under way", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080") ], start = True, release = False }
            , { name = "a press while a key's answer is under way", msgs = [ Page.ThreadsMsg (Threads.OptionKeyed "c2" "8080") ], start = True, release = False }
            , { name = "a press while a used typed answer is under way", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedUsed "c2") ], start = True, release = False }
            , { name = "a press while an entered typed answer is under way", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe"), Page.ThreadsMsg (Threads.TypedKeyed "c2") ], start = True, release = False }
            , { name = "nothing for blank text on the Use button", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "  "), Page.ThreadsMsg (Threads.TypedUsed "c2") ], start = False, release = False }
            , { name = "nothing for blank text on Enter", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "  "), Page.ThreadsMsg (Threads.TypedKeyed "c2") ], start = False, release = False }
            , { name = "no press once the answer has landed", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), landed 1, changed [ answered "c2" "8080" ] ], start = False, release = False }
            , { name = "no press once it has landed and a whole board lacks the card", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), landed 1, loaded 2 [ open "c3" ] ], start = False, release = False }
            , { name = "still a press when only a poll has shown the card answered", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), changed [ answered "c2" "8080" ] ], start = True, release = False }
            , { name = "no press after an answer that docket refused", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), TestPage.replyRefused "page-1:1" "thread c2 was sent" ], start = False, release = False }
            , { name = "still a press after a changes reply that shows the card open", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), changed [ open "c2" ] ], start = True, release = False }
            , { name = "still a press after a whole board that shows the card open", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), loaded 2 [ open "c2", open "c3" ] ], start = True, release = False }
            , { name = "a press while an undo is on its way", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), landed 1, undoable [ answered "c2" "8080" ], Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg (Threads.CardFocused "c3") ], start = True, release = False }
            , { name = "still a press after the undo's reply, while the board shows the card answered", msgs = [ undoable [ answered "c1" "Round each line" ], Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg (Threads.CardFocused "c3"), TestPage.replyLanded "page-1:1" 3 ], start = True, release = False }
            , { name = "no press once the undo has landed", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), landed 1, undoable [ answered "c2" "8080" ], Page.ThreadsMsg Threads.UndoKeyed, landed 2, changed [ open "c2" ], Page.ThreadsMsg (Threads.CardFocused "c3") ], start = False, release = False }
            , { name = "a press while a typed answer's change to a pick is on its way", msgs = [ changed [ answered "c1" "Round none" ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total") ], start = True, release = False }
            , { name = "no press once that pick has landed", msgs = [ changed [ answered "c1" "Round none" ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"), landed 1, changed [ answered "c1" "Round the total" ] ], start = False, release = False }
            , { name = "a press while the answer a card already has is picked again", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round each line") ], start = True, release = False }
            , { name = "no press once a changed pick is undone back to the earlier one", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"), landed 1, undoable [ answered "c1" "Round the total" ] ] ++ undone (answered "c1" "Round each line"), start = False, release = False }
            , { name = "no press once a park of an answered card is undone", msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1"), landed 1, undoable [ parked "c1" ] ] ++ undone (answered "c1" "Round each line"), start = False, release = False }
            , { name = "no press once an answer to a parked card is undone", msgs = [ changed [ parked "c1" ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "Round the total"), landed 1, undoable [ answered "c1" "Round the total" ] ] ++ undone (parked "c1"), start = False, release = False }
            , { name = "no press once the same typed answer, sent again with a trailing space, has landed", msgs = [ changed [ answered "c1" "Round none" ], Page.ThreadsMsg (Threads.TypedChanged "c1" "Round none "), Page.ThreadsMsg (Threads.TypedUsed "c1"), landed 1, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged ], start = False, release = False }
            , { name = "the release while a focused answered card is held", msgs = pressedAway, start = False, release = True }
            , { name = "the release while a card is held without controls", msgs = pressedOnto, start = True, release = True }
            , { name = "no release once that press has ended", msgs = pressedAway ++ [ Page.PressMsg Press.PressEnded ], start = False, release = False }
            ]
        )


savedPages : Test
savedPages =
    describe "a saved page"
        [ test "brings back an answer on its way" <|
            \_ ->
                modelAfter [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080") ]
                    |> roundTrip
                    |> Result.map (TestPage.pressesHeard >> .start)
                    |> Expect.equal (Ok True)
        , test "saved without the keys of a press or an answer under way still decodes, with neither" <|
            \_ ->
                modelAfter [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080"), Page.PressMsg Press.PressStarted ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> List.member key savedBefore) >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map TestPage.pressesHeard
                    |> Expect.equal (Ok { start = False, release = False })
        ]


{-| The keys a model had before any card was held or any park or answer under
way was noted.
-}
savedBefore : List String
savedBefore =
    [ "page", "board", "typed", "open", "optionDetails", "focused", "typing", "bead", "file", "scrollPending", "keyList", "openUnits", "foldedBriefings", "foldedProjects", "layout", "beadTitles", "beadHover" ]


roundTrip : Page.Model -> Result Decode.Error Page.Model
roundTrip model =
    Page.encodeModel model
        |> Decode.decodeValue Page.modelDecoder


{-| c1 is focused when the mouse goes down, and the press focuses c3.
-}
pressedAway : List Page.Msg
pressedAway =
    [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c3") ]


{-| The mouse goes down on c1 while c2 is focused, and the press focuses c1.
-}
pressedOnto : List Page.Msg
pressedOnto =
    [ Page.ThreadsMsg (Threads.CardFocused "c2"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c1") ]


{-| The answered c1 is parked, and the reply arrives while the mouse is down.
-}
parkLandsMidPress : List Page.Msg
parkLandsMidPress =
    [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.PressMsg Press.PressStarted, landed 1, changed [ parked "c1" ] ]


{-| The snapshot names the answered c1 as the one to undo; c1 is drawn without
controls after u once the focus is on c2, and the mouse goes down before docket
has the undo.
-}
undoing : List Page.Msg
undoing =
    [ undoable [ answered "c1" "Round each line" ], Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg (Threads.CardFocused "c2"), Page.PressMsg Press.PressStarted ]


undoLands : List Page.Msg
undoLands =
    [ landed 1, changed [ reopened ] ]


{-| The card c1 as the snapshot shows it once its answer is undone.
-}
reopened : Snapshot.Card
reopened =
    c1


{-| The focused answered c1 makes the press one to record; c3 is then answered
from another page.
-}
answeredElsewhereMidPress : List Page.Msg
answeredElsewhereMidPress =
    [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.PressMsg Press.PressStarted, changed [ answered "c3" "8080" ] ]


{-| c1 holds a typed answer and is focused; another page changes it to a pick
while the mouse is down.
-}
typedToPickedMidPress : List Page.Msg
typedToPickedMidPress =
    [ changed [ answered "c1" "Round none" ]
    , Page.ThreadsMsg (Threads.CardFocused "c1")
    , Page.PressMsg Press.PressStarted
    , changed [ answered "c1" "Round the total" ]
    ]


{-| The reply that takes the page's change of that number.
-}
landed : Int -> Page.Msg
landed number =
    TestPage.replyLanded ("page-1:" ++ String.fromInt number) 2


{-| After a change of c1 that has landed: u, the reply that takes the undo, the
snapshot showing its work, and the focus then on the open c3.
-}
undone : Snapshot.Card -> List Page.Msg
undone card =
    [ Page.ThreadsMsg Threads.UndoKeyed, landed 2, changed [ card ], Page.ThreadsMsg (Threads.CardFocused "c3") ]


linkOfC1 : String -> Event.Event Page.Msg
linkOfC1 kind =
    cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
        |> Query.find [ dataPart kind ]
        |> Event.simulate Event.click


otherOptionOfC1 : Event.Event Page.Msg
otherOptionOfC1 =
    cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c2") ])
        |> Query.find [ tag "button", class "option-dimmed" ]
        |> Event.simulate Event.click


mousedown : Int -> ( String, Encode.Value )
mousedown button =
    Event.custom "mousedown" (Encode.object [ ( "button", Encode.int button ) ])


takesNo : ( String, Encode.Value ) -> Query.Single msg -> Expect.Expectation
takesNo event =
    Event.simulate event >> Event.toResult >> Expect.err


hasControls : String -> Query.Single msg -> Expect.Expectation
hasControls cardId =
    Expect.all
        [ Query.has [ class "actions" ]
        , Query.has [ tag "button", id ("park-" ++ cardId) ]
        , Query.has [ tag "textarea", id ("answer-" ++ cardId) ]
        , Query.find [ tag "button", id ("use-" ++ cardId) ] >> Query.has [ exactText "Use" ]
        ]


hasNoControls : String -> Query.Single msg -> Expect.Expectation
hasNoControls cardId =
    Expect.all
        [ Query.hasNot [ class "actions" ]
        , Query.hasNot [ id ("park-" ++ cardId) ]
        , Query.hasNot [ tag "textarea" ]
        , Query.hasNot [ id ("use-" ++ cardId) ]
        ]


isFolded : Query.Single msg -> Expect.Expectation
isFolded =
    Expect.all [ Query.has [ class "hint-touch" ], Query.hasNot [ class "options" ] ]


hasTwoOptions : Query.Single msg -> Expect.Expectation
hasTwoOptions =
    Query.find [ class "options" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)


{-| What c1 keeps with or without its controls.
-}
keepsPickedAnswer : Query.Single msg -> Expect.Expectation
keepsPickedAnswer =
    Expect.all
        [ hasTwoOptions
        , Query.find [ class "option-picked" ] >> Query.has [ text "Round each line (suggested) ✓" ]
        , Query.find [ dataPart "suggestion" ] >> Query.has [ text "Suggested: " ]
        , Query.has [ text "Readers skip links." ]
        , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 1)
        ]


hasPlace : String -> Query.Single msg -> Expect.Expectation
hasPlace place =
    Query.has [ dataPlace place ]


hasState : String -> Query.Single msg -> Expect.Expectation
hasState state =
    Query.has [ dataState state ]


open : String -> Snapshot.Card
open cardId =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = cardId, source = "shop-42" }


c1 : Snapshot.Card
c1 =
    let
        card : Snapshot.Card
        card =
            open "c1"
    in
    { card
        | question = "Round as shop-7 does in web/cart.go?"
        , options = [ "Round each line", "Round the total" ]
        , recommendation = "Round each line"
        , why = "It is seen at once.\n\nReaders skip links."
        , whyDoc = [ RichText.Paragraph [ RichText.Text "It is seen at once." ], RichText.Paragraph [ RichText.Text "Readers skip links." ] ]
        , details = [ { emptyDetail | title = "Numbers", body = "Ten runs.", bodyDoc = RichText.fromText "Ten runs." } ]
    }


{-| The card as the snapshot shows it once answered.
-}
answered : String -> String -> Snapshot.Card
answered cardId answer =
    let
        card : Snapshot.Card
        card =
            if cardId == "c1" then
                c1

            else
                open cardId
    in
    { card | status = Answered, answer = answer }


parked : String -> Snapshot.Card
parked cardId =
    let
        card : Snapshot.Card
        card =
            answered cardId "Round each line"
    in
    { card | status = Later, answer = "" }


sessions : List Snapshot.Card -> List Snapshot.Session
sessions invoiceCards =
    let
        c4 : Snapshot.Card
        c4 =
            open "c4"

        c5 : Snapshot.Card
        c5 =
            open "c5"
    in
    [ { emptySession | session = "invoice-flow", project = "/home/ba/workspace/shop", cards = invoiceCards }
    , { emptySession
        | session = "orm-post"
        , project = "/home/ba/workspace/blog"
        , cards =
            [ { c4 | status = Answered, answer = "Five years of hand-written SQL" }
            , { c5 | status = Later, options = [ "chart", "gist" ], recommendation = "chart" }
            ]
      }
    ]


loaded : Int -> List Snapshot.Card -> Page.Msg
loaded seq invoiceCards =
    TestPage.boardLoaded { emptyBoard | seq = seq, home = "/home/ba", prefixes = [ "shop" ], sessions = sessions invoiceCards }


changed : List Snapshot.Card -> Page.Msg
changed cards =
    TestPage.boardChanged
        { emptyBoard
            | seq = 2
            , home = "/home/ba"
            , prefixes = [ "shop" ]
            , sessions = [ { emptySession | session = "invoice-flow", project = "/home/ba/workspace/shop", cards = cards } ]
        }


{-| As `changed`, and the snapshot names c1, c2 or c3, the first of the cards,
as the one an undo takes back.
-}
undoable : List Snapshot.Card -> Page.Msg
undoable cards =
    TestPage.boardChanged
        { emptyBoard
            | undo = Maybe.map .id (List.head cards)
            , seq = 2
            , home = "/home/ba"
            , prefixes = [ "shop" ]
            , sessions = [ { emptySession | session = "invoice-flow", project = "/home/ba/workspace/shop", cards = cards } ]
        }


{-| A page that has loaded the mockup snapshot (c1 picked, c2 and c3 open, c4
typed, c5 parked) and then taken the messages.
-}
modelAfter : List Page.Msg -> Page.Model
modelAfter msgs =
    apply (loaded 1 [ answered "c1" "Round each line", open "c2", open "c3" ] :: msgs) TestPage.fresh


cardIn : String -> Page.Model -> Query.Single Page.Msg
cardIn card model =
    viewing model
        |> Query.find [ id ("card-" ++ card) ]
