module State.Changes.SyncSendTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Main
import Page.Page as Page
import State.Changes.SyncFixtures exposing (Controls(..), SendButton, answer, answered, cardShows, changes, controls, failed, headerCount, isSendButton, landed, loadedWith, nextBoard, open, pick, pickedOption, ready, refused, requestsAlong, savedModel, send, sendRefusals, sendRequest, sendShows, sending, sentCard, start, syncLine, twoAnswered, unsentText, withdrawnCard)
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "SyncSend"
        [ sendSuite ]


{-| Send as a change in the queue.
-}
sendSuite : Test
sendSuite =
    describe "Send"
        [ test "goes after every change made before it and before every change made after it" <|
            \_ ->
                requestsAlong [ pick "c1", pick "c2", send, pick "c3", landed 1 2, landed 2 3, landed 3 4 ] start
                    |> Expect.equal
                        [ [ answer 1 "c1" "8080" ]
                        , []
                        , []
                        , []
                        , [ answer 2 "c2" "8080", nextBoard ]
                        , [ sendRequest 3, nextBoard ]
                        , [ answer 4 "c3" "8080", nextBoard ]
                        ]
        , describe "shows at once on the button and on the answered cards"
            (List.map
                (\{ name, msg } ->
                    test name <|
                        \_ ->
                            apply [ msg ] twoAnswered
                                |> Expect.all
                                    [ sendShows (sending "Sending 2 answers…")
                                    , unsentText "c1" (Just "Sending")
                                    , unsentText "c2" (Just "Sending")
                                    , unsentText "c3" Nothing
                                    , syncLine (Just "Sending 1 change…")
                                    ]
                )
                [ { name = "the button clicked", msg = send }
                , { name = "s keyed", msg = Page.ThreadsMsg (Threads.SendKeyed "s1") }
                ]
            )
        , test "takes the picks still queued, and says one answer for one" <|
            \_ ->
                apply [ pick "c1", send ] start
                    |> Expect.all
                        [ sendShows (sending "Sending 1 answer…")
                        , unsentText "c1" (Just "Sending")
                        , unsentText "c2" Nothing
                        , syncLine (Just "Sending 2 changes…")
                        ]
        , test "a pick made while it sends shows as a pick and leaves the button as it is" <|
            \_ ->
                apply [ send, pick "c3" ] twoAnswered
                    |> Expect.all
                        [ cardShows "c3" "answered, picked" 1
                        , unsentText "c1" (Just "Sending")
                        , sendShows (sending "Sending 2 answers…")
                        , headerCount "3/3"
                        ]
        , test "once it lands, the button counts the pick made while it sent and is enabled" <|
            \_ ->
                apply [ send, pick "c3", landed 1 2 ] twoAnswered
                    |> Expect.all
                        [ sendShows (ready "Send 1 answer")
                        , cardsGone [ "c1", "c2" ]
                        , headerCount "1/1"
                        ]
        , test "a pick refused before it goes out drops its card from it" <|
            \_ ->
                apply [ pick "c1", pick "c2", send, refused 1 "thread c1 was withdrawn" ] start
                    |> Expect.all
                        [ sendShows (sending "Sending 1 answer…")
                        , unsentText "c1" Nothing
                        , unsentText "c2" (Just "Sending")
                        ]
        , test "keeps a card picked again ahead of it when only the first pick is refused, and goes once the second lands" <|
            \_ ->
                apply [ pick "c1", Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), send ] start
                    |> Expect.all
                        [ apply [ refused 1 "thread c1 was busy" ] >> sendShows (sending "Sending 1 answer…")
                        , apply [ refused 1 "thread c1 was busy" ] >> unsentText "c1" (Just "Sending")
                        , requestsAlong [ refused 1 "thread c1 was busy", landed 2 2 ]
                            >> Expect.equal [ [ answer 2 "c1" "9090", nextBoard ], [ sendRequest 3, nextBoard ] ]
                        ]
        , describe "whose every card was dropped by refused picks before it went out is dropped"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.before start
                                |> Expect.all
                                    [ \m -> Main.requestsFor m row.reply |> Expect.equal row.want
                                    , apply [ row.reply ] >> sendShows row.button
                                    , apply [ row.reply ] >> syncLine row.line
                                    , apply [ row.reply ] >> sendRefusals row.refusals
                                    ]
                )
                [ { name = "when it took one pick"
                  , before = [ pick "c1", send ]
                  , reply = refused 1 "thread c1 was withdrawn"
                  , want = [ nextBoard ]
                  , button = nothingAnswered
                  , line = Nothing
                  , refusals = [ "Not applied: thread c1 was withdrawn" ]
                  }
                , { name = "when the last of its two picks is refused"
                  , before = [ pick "c1", pick "c2", send, refused 1 "thread c1 was withdrawn" ]
                  , reply = refused 2 "thread c2 was withdrawn"
                  , want = [ nextBoard ]
                  , button = nothingAnswered
                  , line = Nothing
                  , refusals = [ "Not applied: thread c1 was withdrawn", "Not applied: thread c2 was withdrawn" ]
                  }
                , { name = "when both picks of its one card are refused"
                  , before = [ pick "c1", Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), send, refused 1 "thread c1 was busy" ]
                  , reply = refused 2 "thread c1 was withdrawn"
                  , want = [ nextBoard ]
                  , button = nothingAnswered
                  , line = Nothing
                  , refusals = [ "Not applied: thread c1 was withdrawn" ]
                  }
                , { name = "when another change is queued ahead of it"
                  , before = [ pick "c1", Page.ThreadsMsg (Threads.LaterPressed "c2"), send ]
                  , reply = refused 1 "thread c1 was withdrawn"
                  , want = [ Requests.laterRequest "page-1" "page-1:2" "c2", nextBoard ]
                  , button = nothingAnswered
                  , line = Just "Sending 1 change…"
                  , refusals = [ "Not applied: thread c1 was withdrawn" ]
                  }
                , { name = "when another change is queued behind it"
                  , before = [ pick "c1", send, pick "c2" ]
                  , reply = refused 1 "thread c1 was withdrawn"
                  , want = [ answer 3 "c2" "8080", nextBoard ]
                  , button = ready "Send 1 answer"
                  , line = Just "Sending 1 change…"
                  , refusals = [ "Not applied: thread c1 was withdrawn" ]
                  }
                ]
            )
        , describe "makes no change and no request"
            (List.map
                (\{ name, before, msg, line } ->
                    test name <|
                        \_ ->
                            apply before (loadedWith Nothing [ answered "c1" "8080", open "c2" ])
                                |> Expect.all
                                    [ \m -> Main.requestsFor m msg |> Expect.equal []
                                    , apply [ msg ] >> syncLine line
                                    ]
                )
                [ { name = "when its only answer has a queued Later", before = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ], msg = send, line = Just "Sending 1 change…" }
                , { name = "when the button is pressed again while it sends", before = [ send ], msg = send, line = Just "Sending 1 change…" }
                , { name = "when s is keyed while it sends", before = [ send ], msg = Page.ThreadsMsg (Threads.SendKeyed "s1"), line = Just "Sending 1 change…" }
                , { name = "when it has landed and left nothing answered", before = [ send, landed 1 2 ], msg = send, line = Nothing }
                ]
            )
        , describe "locks the controls of the cards it takes, and no others"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.page
                                |> Expect.all
                                    (List.map (controls Locked) row.locked
                                        ++ List.map (controls Enabled) row.enabled
                                    )
                )
                [ { name = "while it is out", page = apply [ send ] twoAnswered, locked = [ "c1", "c2" ], enabled = [ "c3" ] }
                , { name = "while it is queued behind another change", page = apply [ pick "c1", send ] start, locked = [ "c1" ], enabled = [ "c2", "c3" ] }
                , { name = "while it waits to be sent again", page = apply [ send, failed 1 ] twoAnswered, locked = [ "c1", "c2" ], enabled = [ "c3" ] }
                , { name = "on its own stack only", page = apply [ send ] twoStacks, locked = [ "c1" ], enabled = [ "c4" ] }
                , { name = "without a card a refused pick dropped from it", page = apply [ pick "c1", pick "c2", send, refused 1 "thread c1 was withdrawn" ] start, locked = [ "c2" ], enabled = [ "c1", "c3" ] }
                , { name = "not when it was saved in a restored report", page = savedModel [ send ] twoAnswered, locked = [], enabled = [ "c1", "c2", "c3" ] }
                , { name = "until it is refused", page = apply [ send, refused 1 "nothing to send" ] twoAnswered, locked = [], enabled = [ "c1", "c2", "c3" ] }
                , { name = "until Undo removes it before any attempt", page = apply [ pick "c1", send, Page.ThreadsMsg Threads.UndoKeyed ] start, locked = [], enabled = [ "c1", "c2", "c3" ] }
                ]
            )
        , describe "a message for a card it takes does nothing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply (Page.ThreadsMsg (Threads.TypedChanged "c1" "keep it") :: row.before ++ [ Page.ThreadsMsg (Threads.CardFocused "c1") ]) twoAnswered
                                |> Expect.all
                                    [ \m -> Main.requestsFor m row.msg |> Expect.equal []
                                    , apply [ row.msg ] >> syncLine (Just row.line)
                                    , apply [ row.msg ] >> pickedOption "c1" "8080 (suggested) ✓"
                                    , apply [ row.msg ] >> unsentText "c1" (Just "Sending")
                                    , apply [ row.msg ] >> .threads >> .focused >> Expect.equal (Just "c1")
                                    , apply [ row.msg ] >> .threads >> .typed >> Dict.get "c1" >> Expect.equal (Just "keep it")
                                    ]
                )
                [ { name = "an option clicked", before = [ send ], msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), line = "Sending 1 change…" }
                , { name = "an option keyed", before = [ send ], msg = Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090"), line = "Sending 1 change…" }
                , { name = "Later clicked", before = [ send ], msg = Page.ThreadsMsg (Threads.LaterPressed "c1"), line = "Sending 1 change…" }
                , { name = "Park keyed", before = [ send ], msg = Page.ThreadsMsg (Threads.ParkKeyed "c1"), line = "Sending 1 change…" }
                , { name = "Use clicked on typed text", before = [ send ], msg = Page.ThreadsMsg (Threads.TypedUsed "c1"), line = "Sending 1 change…" }
                , { name = "Enter keyed on typed text", before = [ send ], msg = Page.ThreadsMsg (Threads.TypedKeyed "c1"), line = "Sending 1 change…" }
                , { name = "an option clicked while it is queued behind another change", before = [ pick "c3", send ], msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), line = "Sending 2 changes…" }
                , { name = "an option clicked while it waits to be sent again", before = [ send, failed 1 ], msg = Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), line = "No connection: 1 change waits to send. Retrying in 1 s." }
                ]
            )
        , test "saved in a restored report leaves its cards to be picked, and the pick discards it" <|
            \_ ->
                savedModel [ send ] twoAnswered
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090")) |> Expect.equal [ answer 1 "c1" "9090" ]
                        , apply [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ] >> pickedOption "c1" "9090 ✓"
                        , apply [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ] >> unsentText "c1" (Just "Not sent yet")
                        , apply [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ] >> unsentText "c2" Nothing
                        , apply [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ] >> sendShows (ready "Send 2 answers")
                        ]
        , test "of one stack leaves another stack's button to be pressed" <|
            \_ ->
                apply [ send ] twoStacks
                    |> Expect.all
                        [ stackSendShows "s1" (sending "Sending 1 answer…")
                        , stackSendShows "s2" (ready "Send 1 answer")
                        , \m -> Main.requestsFor (apply [ landed 1 2 ] m) (Page.ThreadsMsg (Threads.SendPressed "s2")) |> Expect.equal [ Requests.sendRequest "page-1" "page-1:2" "s2" ]
                        ]
        , test "whose reply was lost is sent again with its id, and the cards then show sent" <|
            \_ ->
                apply [ send, failed 1 ] twoAnswered
                    |> Expect.all
                        [ sendShows (sending "Sending 2 answers…")
                        , \m -> Main.requestsFor m Page.RetryTicked |> Expect.equal [ sendRequest 1 ]
                        , apply [ Page.RetryTicked, landed 1 2 ] >> cardsGone [ "c1", "c2" ]
                        , apply [ Page.RetryTicked, landed 1 2 ] >> sendShows nothingAnswered
                        , apply [ Page.RetryTicked, landed 1 2 ] >> syncLine Nothing
                        ]
        , test "keeps its count when the board shows its cards sent before the resend lands" <|
            \_ ->
                apply [ send, failed 1, changes 2 [ sentCard "c1", sentCard "c2" ] ] twoAnswered
                    |> sendShows (sending "Sending 2 answers…")
        , describe "once landed, the board's replies are shown with it laid over them"
            (List.map
                (\{ name, msgs, gone } ->
                    test name <|
                        \_ ->
                            apply ([ send, landed 1 3 ] ++ msgs) twoAnswered
                                |> cardsGone gone
                )
                [ { name = "before the board is fetched its cards show sent", msgs = [], gone = [ "c1", "c2" ] }
                , { name = "a reply older than it brings no card back", msgs = [ changes 2 [ answered "c1" "8080", answered "c2" "9090" ] ], gone = [ "c1", "c2" ] }
                , { name = "a board at its seq is shown as it is", msgs = [ changes 3 [ open "c1", sentCard "c2" ] ], gone = [ "c2" ] }
                ]
            )
        , test "once landed, a stack with no card left is gone" <|
            \_ ->
                loadedWith Nothing [ answered "c1" "8080" ]
                    |> apply [ send, landed 1 2 ]
                    |> viewing
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Query.count (Expect.equal 0)
        , test "refused, says why by the button, shows the board's state and fetches it again" <|
            \_ ->
                apply [ send ] twoAnswered
                    |> Expect.all
                        [ \m -> Main.requestsFor m (refused 1 "nothing to send") |> Expect.equal [ nextBoard ]
                        , apply [ refused 1 "nothing to send" ] >> sendRefusals [ "Not sent: nothing to send" ]
                        , apply [ refused 1 "nothing to send" ] >> sendShows (ready "Send 2 answers")
                        , apply [ refused 1 "nothing to send" ] >> unsentText "c1" Nothing
                        , apply [ refused 1 "nothing to send" ] >> syncLine Nothing
                        , apply [ refused 1 "nothing to send", changes 2 [ open "c1", open "c2" ] ] >> sendShows nothingAnswered
                        ]
        , describe "a refusal's line below the button"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            apply ([ send, refused 1 "nothing to send" ] ++ msgs) twoAnswered
                                |> sendRefusals want
                )
                [ { name = "stays when the board changes", msgs = [ changes 2 [ open "c1" ] ], want = [ "Not sent: nothing to send" ] }
                , { name = "stays through a pick on the stack", msgs = [ pick "c3" ], want = [ "Not sent: nothing to send" ] }
                , { name = "goes with the next Send on the stack", msgs = [ send ], want = [] }
                , { name = "goes once the stack has left the board", msgs = [ changes 2 [ sentCard "c1", sentCard "c2", withdrawnCard "c3" ], changes 3 [ open "c4" ] ], want = [] }
                ]
            )
        , test "a refusal that arrives after the stack left the board leaves no line for its next card" <|
            \_ ->
                apply [ send, changes 2 [ sentCard "c1", sentCard "c2", withdrawnCard "c3" ], refused 1 "nothing to send", changes 3 [ open "c4" ] ] twoAnswered
                    |> sendRefusals []
        , test "a refusal's line stays through another stack's Send" <|
            \_ ->
                apply [ send, refused 1 "nothing to send", Page.ThreadsMsg (Threads.SendPressed "s2") ] twoStacks
                    |> sendRefusals [ "Not sent: nothing to send" ]
        , describe "Undo"
            [ test "of a Send behind a pick removes it, sends nothing for it and leaves the focus" <|
                \_ ->
                    apply [ pick "c1", send ] start
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [ nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> sendShows (ready "Send 1 answer")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> unsentText "c1" (Just "Not sent yet")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> .threads >> .focused >> Expect.equal (Just "c2")
                            ]
            , test "of a Send behind a pick that waits to be sent again removes it" <|
                \_ ->
                    apply [ pick "c1", send, failed 1 ] start
                        |> Expect.all
                            [ apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> sendShows (ready "Send 1 answer")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> requestsAlong [ Page.RetryTicked, landed 1 2 ] >> Expect.equal [ [ answer 1 "c1" "8080" ], [ nextBoard ] ]
                            ]
            , describe "with only a Send that cannot be taken back does nothing"
                (List.map
                    (\{ name, boardUndo, msgs, line } ->
                        test name <|
                            \_ ->
                                loadedWith boardUndo [ answered "c1" "8080", open "c2" ]
                                    |> apply (Page.ThreadsMsg (Threads.CardFocused "c2") :: msgs)
                                    |> Expect.all
                                        [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal []
                                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> .threads >> .focused >> Expect.equal (Just "c2")
                                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine line
                                        ]
                    )
                    [ { name = "one in flight", boardUndo = Nothing, msgs = [ send ], line = Just "Sending 1 change…" }
                    , { name = "one in flight, the board's undo card among those it takes", boardUndo = Just "c1", msgs = [ send ], line = Just "Sending 1 change…" }
                    , { name = "one waiting to be sent again", boardUndo = Nothing, msgs = [ send, failed 1 ], line = Just "No connection: 1 change waits to send. Retrying in 1 s." }
                    , { name = "one waiting to be sent again, the board's undo card among those it takes", boardUndo = Just "c1", msgs = [ send, failed 1 ], line = Just "No connection: 1 change waits to send. Retrying in 1 s." }
                    , { name = "one landed", boardUndo = Nothing, msgs = [ send, landed 1 2 ], line = Nothing }
                    , { name = "one landed, the board's undo card among those it took", boardUndo = Just "c1", msgs = [ send, landed 1 2 ], line = Nothing }
                    ]
                )
            , test "past a Send in flight takes back the board's undo card when the Send does not take it" <|
                \_ ->
                    loadedWith (Just "c3") [ answered "c1" "8080", open "c2", laterCard "c3" ]
                        |> apply [ send ]
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [ Requests.undoRequest "page-1" "page-1:2" "c3", nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> .threads >> .focused >> Expect.equal (Just "c3")
                            ]
            , test "past a Send waiting to be sent again takes back the board's undo card when the Send does not take it" <|
                \_ ->
                    loadedWith (Just "c3") [ answered "c1" "8080", open "c2", laterCard "c3" ]
                        |> apply [ send, failed 1 ]
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, Page.RetryTicked, landed 1 2 ] >> Expect.equal [ [], [ sendRequest 1 ], [ Requests.undoRequest "page-1" "page-1:2" "c3", nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> .threads >> .focused >> Expect.equal (Just "c3")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> unsentText "c1" (Just "Sending")
                            ]
            , test "takes back a pick made while a Send waits to be sent again, then nothing" <|
                \_ ->
                    apply [ send, failed 1, pick "c3" ] twoAnswered
                        |> Expect.all
                            [ apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c3" "open" 0
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> sendShows (sending "Sending 2 answers…")
                            , requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed, Page.RetryTicked, landed 1 2 ] >> Expect.equal [ [], [], [ sendRequest 1 ], [ nextBoard ] ]
                            ]
            , test "past a Send in flight takes back the newest change on a card it does not take" <|
                \_ ->
                    apply [ Page.ThreadsMsg (Threads.LaterPressed "c2"), landed 1 2, pick "c1", landed 2 3, send ] start
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 3 4 ] >> Expect.equal [ [], [ Requests.undoRequest "page-1" "page-1:4" "c2", nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> .threads >> .focused >> Expect.equal (Just "c2")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c2" "open" 1
                            ]
            , test "past a Send in flight takes back the later of two changes on cards it does not take" <|
                \_ ->
                    apply [ Page.ThreadsMsg (Threads.LaterPressed "c2"), landed 1 2, Page.ThreadsMsg (Threads.LaterPressed "c3"), landed 2 3, pick "c1", landed 3 4, send, Page.ThreadsMsg Threads.UndoKeyed ] start
                        |> .threads
                        |> .focused
                        |> Expect.equal (Just "c3")
            , test "takes back a pick made while a Send is in flight, then nothing" <|
                \_ ->
                    apply [ send, pick "c3" ] twoAnswered
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [], [ nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c3" "open" 0
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> sendShows (sending "Sending 2 answers…")
                            ]
            ]
        ]


nothingAnswered : SendButton
nothingAnswered =
    { state = "nothing answered", label = "Send 0 answers", enabled = False }


stackSendShows : String -> SendButton -> Page.Model -> Expect.Expectation
stackSendShows session want =
    viewing
        >> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]
        >> Query.find [ dataPiece "send" ]
        >> isSendButton want


{-| Of c1 and c2, the page draws all but these.
-}
cardsGone : List String -> Page.Model -> Expect.Expectation
cardsGone gone =
    viewing
        >> Expect.all (List.map (drawnUnless gone) [ "c1", "c2" ])


drawnUnless : List String -> String -> Query.Single Page.Msg -> Expect.Expectation
drawnUnless gone cardId =
    Query.findAll [ Selector.id ("card-" ++ cardId) ]
        >> Query.count
            (Expect.equal
                (if List.member cardId gone then
                    0

                 else
                    1
                )
            )


{-| Two stacks, s1 and s2, each with one answered card.
-}
twoStacks : Page.Model
twoStacks =
    apply
        [ TestPage.boardLoaded
            { emptyBoard
                | sessions =
                    [ Fixtures.session [ answered "c1" "8080" ]
                    , { emptySession | session = "s2", cards = [ answered "c4" "8080" ] }
                    ]
            }
        ]
        TestPage.fresh


laterCard : String -> Snapshot.Card
laterCard cardId =
    let
        card : Snapshot.Card
        card =
            open cardId
    in
    { card | status = Later }
