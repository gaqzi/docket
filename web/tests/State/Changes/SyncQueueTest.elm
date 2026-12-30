module State.Changes.SyncQueueTest exposing (suite)

{-| The queue of the owner's changes, driven through the page: what is sent and
when, what a card shows meanwhile, and the line at the bottom left of the window.
-}

import Connection.Requests as Requests
import Expect
import Html.Attributes
import Http
import Json.Decode as Decode
import Main
import Page.Page as Page
import Page.PageView as PageView
import Page.SyncLine as SyncLine
import State.Changes.Change as Change
import State.Changes.SyncFixtures exposing (answer, answered, boardOf, cardShows, changes, close, failed, headerCount, landed, loadedWith, nextBoard, open, pick, pickedOption, ready, refused, reloaded, requestsAlong, restored, savedModel, send, sendRefusals, sendRequest, sendShows, sending, start, status, stored, storedPick, syncLine, twoAnswered, unsentText, whole, withClosable)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart)
import Threads.Threads as Threads


suite : Test
suite =
    describe "SyncQueue"
        [ describe "a change shows on its card at once, is sent, and focus moves on"
            (List.map changeRow
                [ { name = "an option clicked", msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ], want = answer 1 "c1" "9090", state = "answered, picked" }
                , { name = "an option keyed", msgs = [ Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090") ], want = answer 1 "c1" "9090", state = "answered, picked" }
                , { name = "a typed answer used", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "keep it"), Page.ThreadsMsg (Threads.TypedUsed "c1") ], want = answer 1 "c1" "keep it", state = "answered, typed" }
                , { name = "Later clicked", msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ], want = Requests.laterRequest "page-1" "page-1:1" "c1", state = "parked" }
                , { name = "Park keyed", msgs = [ Page.ThreadsMsg (Threads.ParkKeyed "c1") ], want = Requests.laterRequest "page-1" "page-1:1" "c1", state = "parked" }
                ]
            )
        , test "changes go one at a time in the order made, each numbered from 1" <|
            \_ ->
                requestsAlong [ pick "c1", pick "c2", pick "c3", landed 1 2, landed 2 3, landed 3 4 ] start
                    |> Expect.equal
                        [ [ answer 1 "c1" "8080" ]
                        , []
                        , []
                        , [ answer 2 "c2" "8080", nextBoard ]
                        , [ answer 3 "c3" "8080", nextBoard ]
                        , [ nextBoard ]
                        ]
        , test "a reply for another change than the one out does nothing" <|
            \_ ->
                apply [ pick "c1", pick "c2" ] start
                    |> Expect.all
                        [ \m -> Main.requestsFor m (landed 2 2) |> Expect.equal []
                        , apply [ landed 2 2 ] >> syncLine (Just "Sending 2 changes…")
                        ]
        , test "a second pick on a card shows over the first" <|
            \_ ->
                apply [ pick "c1", Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090") ] start
                    |> pickedOption "c1" "9090 ✓"
        , test "the title, the stack's count and its send button count the pick at once" <|
            \_ ->
                apply [ pick "c1" ] start
                    |> Expect.all
                        [ PageView.document >> .title >> Expect.equal "(2) docket"
                        , headerCount "1/3"
                        , sendShows (ready "Send 1 answer")
                        ]
        , test "the wait after the nth failed attempt doubles from 1 s to 10 s" <|
            \_ ->
                List.map UnsentChanges.retryWait [ 1, 2, 3, 4, 5, 6, 9 ]
                    |> Expect.equal [ 1, 2, 4, 8, 10, 10, 10 ]
        , describe "a failed attempt is sent again, with the same id, once the wait ends"
            (List.map retryRow
                [ { n = 1, failure = Http.NetworkError_, wait = 1 }
                , { n = 2, failure = Http.Timeout_, wait = 2 }
                , { n = 3, failure = status 503 "", wait = 4 }
                , { n = 4, failure = status 500 "", wait = 8 }
                , { n = 5, failure = Http.NetworkError_, wait = 10 }
                , { n = 9, failure = Http.NetworkError_, wait = 10 }
                ]
            )
        , test "the wait starts again at 1 s after a change lands" <|
            \_ ->
                apply [ pick "c1", pick "c2" ] start
                    |> failedAttempts 3 Change.Failed
                    |> untilSent
                    |> apply [ landed 1 2, failed 2 ]
                    |> ticksToSend
                    |> Expect.equal ( 1, [ answer 2 "c2" "8080" ] )
        , test "a tick sends nothing with an empty queue or while an attempt is out" <|
            \_ ->
                [ start, apply [ pick "c1" ] start ]
                    |> List.map (\m -> Main.requestsFor m Page.RetryTicked)
                    |> Expect.equal [ [], [] ]
        , describe "the line at the bottom left of the window"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            apply msgs start
                                |> syncLine want
                )
                [ { name = "is not there with nothing to send", msgs = [], want = Nothing }
                , { name = "counts one change being sent", msgs = [ pick "c1" ], want = Just "Sending 1 change…" }
                , { name = "counts two changes being sent", msgs = [ pick "c1", pick "c2" ], want = Just "Sending 2 changes…" }
                , { name = "counts one change waiting", msgs = [ pick "c1", failed 1 ], want = Just "No connection: 1 change waits to send. Retrying in 1 s." }
                , { name = "counts two changes waiting", msgs = [ pick "c1", pick "c2", failed 1 ], want = Just "No connection: 2 changes wait to send. Retrying in 1 s." }
                , { name = "shows the whole wait when it starts", msgs = thirdFailure, want = Just "No connection: 1 change waits to send. Retrying in 4 s." }
                , { name = "counts down each second", msgs = thirdFailure ++ [ Page.RetryTicked ], want = Just "No connection: 1 change waits to send. Retrying in 3 s." }
                , { name = "says sending again once the wait ends", msgs = [ pick "c1", failed 1, Page.RetryTicked ], want = Just "Sending 1 change…" }
                , { name = "is gone once the queue is empty", msgs = [ pick "c1", landed 1 2 ], want = Nothing }
                ]
            )
        , test "a pick whose reply was lost lands on the resend and loses its mark" <|
            \_ ->
                apply [ pick "c1", failed 1 ] start
                    |> Expect.all
                        [ cardShows "c1" "answered, picked" 1
                        , \m -> Main.requestsFor m Page.RetryTicked |> Expect.equal [ answer 1 "c1" "8080" ]
                        , apply [ Page.RetryTicked, landed 1 2 ] >> cardShows "c1" "answered, picked" 0
                        , apply [ Page.RetryTicked, landed 1 2 ] >> syncLine Nothing
                        ]
        , describe "the board's replies are shown with the changes laid over them"
            (List.map
                (\{ name, msgs, state, unsent } ->
                    test name <|
                        \_ ->
                            apply (pick "c1" :: msgs) start
                                |> cardShows "c1" state unsent
                )
                [ { name = "changes from before the change lands leave the card answered", msgs = [ changes 2 [ open "c1", open "c2" ] ], state = "answered, picked", unsent = 1 }
                , { name = "a whole board from before the change lands leaves the card answered", msgs = [ whole 2 [ open "c1", open "c2" ] ], state = "answered, picked", unsent = 1 }
                , { name = "a landed change shows without the mark before the board is fetched", msgs = [ landed 1 2 ], state = "answered, picked", unsent = 0 }
                , { name = "a reply older than a landed change leaves the card answered", msgs = [ landed 1 3, changes 2 [ open "c1" ] ], state = "answered, picked", unsent = 0 }
                , { name = "a board at the landed change's seq is shown as it is", msgs = [ landed 1 2, changes 2 [ open "c1" ] ], state = "open", unsent = 0 }
                , { name = "a whole board is shown as it is once the change has landed", msgs = [ landed 1 5, whole 3 [ open "c1", open "c2" ] ], state = "open", unsent = 0 }
                ]
            )
        , test "a refusal drops the change, says why on its card and sends the next" <|
            \_ ->
                apply [ pick "c1", pick "c2" ] start
                    |> Expect.all
                        [ \m -> Main.requestsFor m (refused 1 "thread c1 was withdrawn") |> Expect.equal [ answer 2 "c2" "8080", nextBoard ]
                        , apply [ refused 1 "thread c1 was withdrawn" ] >> cardShows "c1" "open" 0
                        , apply [ refused 1 "thread c1 was withdrawn" ]
                            >> viewing
                            >> Query.find [ Selector.id "card-c1" ]
                            >> Query.find [ dataPart "refused" ]
                            >> Query.has [ Selector.exactText "Not applied: thread c1 was withdrawn" ]
                        ]
        , describe "a follow-up quotes the card it follows as the page draws that card, and keeps its own mark"
            (List.map
                (\{ name, cards, msgs, quoted } ->
                    test name <|
                        \_ ->
                            loadedWith Nothing cards
                                |> apply msgs
                                |> Expect.all [ quoteReads quoted, cardShows "c2" "open" 0 ]
                )
                [ { name = "a pick not yet taken is quoted", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1" ], quoted = "8080" }
                , { name = "a typed answer not yet taken is quoted", cards = [ open "c1", follower "c1" "" ], msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "keep it"), Page.ThreadsMsg (Threads.TypedUsed "c1") ], quoted = "keep it" }
                , { name = "a pick docket took is quoted before the board shows it", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1", landed 1 2 ], quoted = "8080" }
                , { name = "a card shown as sent before the board shows it keeps its answer quoted", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1", send, landed 1 2, landed 2 3 ], quoted = "8080" }
                , { name = "a changed answer not yet taken replaces the quoted one", cards = [ answered "c1" "9090", follower "c1" "9090" ], msgs = [ pick "c1" ], quoted = "8080" }
                , { name = "a card set aside loses the quoted answer", cards = [ answered "c1" "8080", follower "c1" "8080" ], msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ], quoted = "" }
                , { name = "a pick being undone loses the quoted answer"
                  , cards = [ open "c1", follower "c1" "" ]
                  , msgs = [ pick "c1", landed 1 2, TestPage.boardChanged (boardOf 2 (Just "c1") [ answered "c1" "8080", follower "c1" "8080" ]), Page.ThreadsMsg Threads.UndoKeyed ]
                  , quoted = ""
                  }
                , { name = "a quote saved without its card's id stays as served", cards = [ open "c1", follower "" "" ], msgs = [ pick "c1" ], quoted = "" }
                , { name = "a card the board no longer holds leaves the quote as served", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1", whole 2 [ follower "c1" "9090" ] ], quoted = "9090" }
                ]
            )
        , test "a follow-up's quote goes back when the change of the card it follows is refused" <|
            \_ ->
                loadedWith Nothing [ open "c1", follower "c1" "" ]
                    |> apply [ pick "c1" ]
                    |> Expect.all
                        [ quoteReads "8080"
                        , apply [ refused 1 "thread c1 was withdrawn" ] >> quoteReads ""
                        ]
        , describe "a refusal's mark on its card"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            apply ([ pick "c1", refused 1 "thread c1 was withdrawn" ] ++ msgs) start
                                |> viewing
                                |> Query.find [ Selector.id "card-c1" ]
                                |> Query.findAll [ dataPart "refused" ]
                                |> Query.count (Expect.equal want)
                )
                [ { name = "stays when the board changes", msgs = [ changes 2 [ open "c1" ] ], want = 1 }
                , { name = "stays through a change on another card", msgs = [ pick "c2" ], want = 1 }
                , { name = "goes with the owner's next pick on the card", msgs = [ pick "c1" ], want = 0 }
                , { name = "goes when the owner puts the card off", msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ], want = 0 }
                , { name = "goes once the card has left the board", msgs = [ whole 2 [ open "c2" ], whole 3 [ open "c1", open "c2" ] ], want = 0 }
                ]
            )
        , describe "a refused typed answer goes back in its field"
            (List.map
                (\{ name, typedSince, want } ->
                    test name <|
                        \_ ->
                            apply ([ Page.ThreadsMsg (Threads.TypedChanged "c1" "keep it"), Page.ThreadsMsg (Threads.TypedUsed "c1") ] ++ typedSince ++ [ refused 1 "thread c1 already sent" ]) start
                                |> viewing
                                |> Query.find [ Selector.id "card-c1" ]
                                |> Query.find [ Selector.tag "textarea" ]
                                |> Query.has [ Selector.attribute (Html.Attributes.value want) ]
                )
                [ { name = "when nothing was typed since", typedSince = [], want = "keep it" }
                , { name = "but not over newer typing", typedSince = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "newer") ], want = "newer" }
                ]
            )
        , describe "Undo"
            [ test "takes back a pick made in another tab: sends its card and moves focus there" <|
                \_ ->
                    elsewhere
                        |> Expect.all
                            [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal [ Requests.undoRequest "page-1" "page-1:1" "c3" ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> TestPage.focusedThread >> Expect.equal (Just "c3")
                            ]
            , describe "of another tab's pick keeps the card as shown until the reply"
                (List.map
                    (\{ name, msgs, state, unsent } ->
                        test name <|
                            \_ ->
                                apply (Page.ThreadsMsg Threads.UndoKeyed :: msgs) elsewhere
                                    |> cardShows "c3" state unsent
                    )
                    [ { name = "marked at once", msgs = [], state = "answered, picked", unsent = 1 }
                    , { name = "even when the board already shows it taken back", msgs = [ changes 2 [ open "c3" ] ], state = "answered, picked", unsent = 1 }
                    , { name = "then shows the board's state", msgs = [ changes 2 [ open "c3" ], landed 1 2 ], state = "open", unsent = 0 }
                    , { name = "then shows the board fetched after it", msgs = [ landed 1 2, changes 2 [ open "c3" ] ], state = "open", unsent = 0 }
                    ]
                )
            , test "does nothing with no change queued and none on the board" <|
                \_ ->
                    start
                        |> Expect.all
                            [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal []
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine Nothing
                            ]
            , test "of a change that is out queues behind it, names its card and shows it open" <|
                \_ ->
                    apply [ pick "c1" ] elsewhere
                        |> Expect.all
                            [ \m -> requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] m |> Expect.equal [ [], [ Requests.undoRequest "page-1" "page-1:2" "c1", nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c1" "open" 1
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "Sending 2 changes…")
                            ]
            , describe "of a change that failed and waits removes it and sends nothing"
                (List.map
                    (\{ name, msgs, card, state } ->
                        test name <|
                            \_ ->
                                apply msgs start
                                    |> Expect.all
                                        [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal []
                                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows card state 0
                                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine Nothing
                                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> requestsAlong (List.repeat 12 Page.RetryTicked) >> List.concat >> Expect.equal []
                                        ]
                    )
                    [ { name = "a pick", msgs = [ pick "c1", failed 1 ], card = "c1", state = "open" }
                    , { name = "a queued Undo", msgs = [ pick "c1", landed 1 2, Page.ThreadsMsg Threads.UndoKeyed, failed 2 ], card = "c1", state = "answered, picked" }
                    ]
                )
            , test "twice with two changes waiting removes both, newest first, and sends nothing" <|
                \_ ->
                    apply [ pick "c1", pick "c2", failed 1 ] start
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> Expect.equal [ [], [] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine Nothing
                            ]
            , test "of the waiting head lets the next change go at once, its wait starting at 1 s" <|
                \_ ->
                    apply [ pick "c1" ] start
                        |> failedAttempts 3 Change.Failed
                        |> apply [ Page.ThreadsMsg Threads.UndoKeyed ]
                        |> Expect.all
                            [ \m -> Main.requestsFor m (pick "c2") |> Expect.equal [ answer 2 "c2" "8080" ]
                            , apply [ pick "c2", failed 2 ] >> ticksToSend >> Expect.equal ( 1, [ answer 2 "c2" "8080" ] )
                            ]
            , test "of a change not yet sent removes it and sends nothing" <|
                \_ ->
                    apply [ pick "c1", pick "c2" ] start
                        |> Expect.all
                            [ \m -> requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] m |> Expect.equal [ [], [ nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c2" "open" 0
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            ]
            , test "of a landed change the board does not hold yet names that change's card" <|
                \_ ->
                    apply [ pick "c1", landed 1 2 ] elsewhere
                        |> Expect.all
                            [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal [ Requests.undoRequest "page-1" "page-1:2" "c1" ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c1" "open" 1
                            ]
            , test "shows the card as it was before the undone change" <|
                \_ ->
                    loadedWith Nothing [ answered "c1" "8080", open "c2" ]
                        |> apply [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), Page.ThreadsMsg Threads.UndoKeyed ]
                        |> Expect.all
                            [ pickedOption "c1" "8080 (suggested) ✓"
                            , cardShows "c1" "answered, picked" 1
                            ]
            , test "that has landed still holds over a reply older than it" <|
                \_ ->
                    apply [ pick "c1", Page.ThreadsMsg Threads.UndoKeyed, landed 1 2, landed 2 3, changes 2 [ answered "c1" "8080" ] ] start
                        |> cardShows "c1" "open" 0
            , test "again while the first is queued removes that Undo and sends nothing" <|
                \_ ->
                    apply [ pick "c1" ] elsewhere
                        |> Expect.all
                            [ requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [], [ nextBoard ] ]
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c1" "answered, picked" 1
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            , apply [ Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed, Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c1" "open" 1
                            ]
            , test "of a pick made over one since refused shows the board's state" <|
                \_ ->
                    apply [ pick "c1", Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), refused 1 "thread c1 was withdrawn", Page.ThreadsMsg Threads.UndoKeyed ] start
                        |> cardShows "c1" "open" 1
            , test "queued behind a pick that is refused is dropped with it" <|
                \_ ->
                    apply [ pick "c1", Page.ThreadsMsg Threads.UndoKeyed ] start
                        |> Expect.all
                            [ \m -> Main.requestsFor m (refused 1 "thread c1 was withdrawn") |> Expect.equal [ nextBoard ]
                            , apply [ refused 1 "thread c1 was withdrawn" ] >> syncLine Nothing
                            ]
            ]
        , describe "the encoded model's queue decodes to the one saved"
            (List.map
                (\{ name, saved } ->
                    test name <|
                        \_ ->
                            Decode.decodeValue Page.modelDecoder (Page.encodeModel saved)
                                |> Result.map .sync
                                |> Expect.equal (Ok saved.sync)
                )
                [ { name = "with pick history, a landed change, a refusal and a failed wait"
                  , saved = apply [ pick "c1", refused 1 "thread c1 was withdrawn", pick "c2", landed 2 2, pick "c3", failed 3 ] start
                  }
                , { name = "with nothing pending but picks made"
                  , saved = apply [ pick "c1", landed 1 2, changes 2 [ answered "c1" "8080" ] ] start
                  }
                , { name = "restored from a report", saved = restored }
                , { name = "with stored changes pending"
                  , saved = reloaded (stored [ storedPick 1 "c1" "8080" ]) |> apply [ whole 1 [ open "c1", open "c2" ], pick "c2" ]
                  }
                , { name = "with a Send waiting to be sent again", saved = apply [ send, failed 1 ] twoAnswered }
                , { name = "with a landed Send", saved = apply [ send, landed 1 2 ] twoAnswered }
                , { name = "with a refused Send", saved = apply [ send, refused 1 "nothing to send" ] twoAnswered }
                , { name = "with a close waiting to be sent again", saved = apply [ close, failed 1 ] withClosable }
                , { name = "with a landed close", saved = apply [ close, landed 1 2 ] withClosable }
                , { name = "with a refused close", saved = apply [ close, refused 1 "rex could not close the tab" ] withClosable }
                ]
            )
        , test "a queue saved before Send joined it still decodes" <|
            \_ ->
                """{"made":1,"pending":[{"id":"page-0:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}],"landed":[],"past":[],"refusals":{},"wait":0,"failures":0,"paused":false}"""
                    |> Decode.decodeString UnsentChanges.decoder
                    |> Result.map (SyncLine.progress >> SyncLine.sentence)
                    |> Expect.equal (Ok (Just "Sending 1 change…"))
        , test "a model saved before the queue still decodes" <|
            \_ ->
                """{"page":"page-0","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null}"""
                    |> Decode.decodeString Page.modelDecoder
                    |> Result.map .page
                    |> Expect.equal (Ok "page-0")
        , describe "a restored report's queue"
            [ test "of a saved model is shown as saved and triggers nothing" <|
                \_ ->
                    restored
                        |> Expect.all
                            [ cardShows "c1" "answered, picked" 1
                            , syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , requestsAlong (List.repeat 12 Page.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , describe "is never sent: the owner's first change discards it and acts as on a fresh page"
                (List.map firstChangeRow
                    [ { name = "a pick on a saved model", page = restored, msg = pick "c2", want = [ answer 1 "c2" "8080" ], line = Just "Sending 1 change…" }
                    , { name = "Later on a saved model", page = restored, msg = Page.ThreadsMsg (Threads.LaterPressed "c2"), want = [ Requests.laterRequest "page-1" "page-1:1" "c2" ], line = Just "Sending 1 change…" }
                    , { name = "Undo on a saved model, with none on the board", page = restored, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [], line = Nothing }
                    , { name = "Undo on a saved model, with one on the board"
                      , page = savedModel [ pick "c1" ] elsewhere
                      , msg = Page.ThreadsMsg Threads.UndoKeyed
                      , want = [ Requests.undoRequest "page-1" "page-1:1" "c3" ]
                      , line = Just "Sending 1 change…"
                      }
                    , { name = "Send on a saved model, with an answer on the board"
                      , page = savedModel [ pick "c1" ] elsewhere
                      , msg = send
                      , want = [ sendRequest 1 ]
                      , line = Just "Sending 1 change…"
                      }
                    , { name = "a pick over a change that had landed"
                      , page = savedModel [ pick "c1", TestPage.replyLanded "page-0:1" 2 ] start
                      , msg = pick "c2"
                      , want = [ answer 1 "c2" "8080" ]
                      , line = Just "Sending 1 change…"
                      }
                    ]
                )
            , test "leaves no pick history for a later Undo" <|
                \_ ->
                    restored
                        |> apply [ TestPage.boardChanged (boardOf 2 (Just "c1") [ answered "c1" "8080", open "c2" ]), Page.ThreadsMsg Threads.UndoKeyed ]
                        |> cardShows "c1" "answered, picked" 1
            , test "shows a saved Send as sending and never sends it" <|
                \_ ->
                    savedModel [ send, TestPage.replyFailed "page-0:1" ] twoAnswered
                        |> Expect.all
                            [ sendShows (sending "Sending 2 answers…")
                            , unsentText "c1" (Just "Sending")
                            , requestsAlong (List.repeat 12 Page.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , test "shows a saved send refusal" <|
                \_ ->
                    savedModel [ send, TestPage.replyRefused "page-0:1" "nothing to send" ] twoAnswered
                        |> sendRefusals [ "Not sent: nothing to send" ]
            ]
        ]


firstChangeRow : { name : String, page : Page.Model, msg : Page.Msg, want : List Requests.Request, line : Maybe String } -> Test
firstChangeRow row =
    test row.name <|
        \_ ->
            row.page
                |> Expect.all
                    [ \m -> Main.requestsFor m row.msg |> Expect.equal row.want
                    , apply [ row.msg ] >> cardShows "c1" "open" 0
                    , apply [ row.msg ] >> syncLine row.line
                    , apply [ row.msg ] >> requestsAlong (List.repeat 12 Page.RetryTicked) >> List.concat >> Expect.equal []
                    ]


changeRow : { name : String, msgs : List Page.Msg, want : Requests.Request, state : String } -> Test
changeRow row =
    test row.name <|
        \_ ->
            start
                |> Expect.all
                    [ requestsAlong row.msgs >> List.concat >> Expect.equal [ row.want ]
                    , apply row.msgs >> cardShows "c1" row.state 1
                    , apply row.msgs >> TestPage.focusedThread >> Expect.equal (Just "c2")
                    ]


retryRow : { n : Int, failure : Http.Response String, wait : Int } -> Test
retryRow row =
    test ("attempt " ++ String.fromInt row.n ++ " is followed by a wait of " ++ String.fromInt row.wait ++ " s") <|
        \_ ->
            apply [ pick "c1" ] start
                |> failedAttempts row.n (Requests.changeResult row.failure)
                |> ticksToSend
                |> Expect.equal ( row.wait, [ answer 1 "c1" "8080" ] )


thirdFailure : List Page.Msg
thirdFailure =
    [ pick "c1", failed 1, Page.RetryTicked, failed 1, Page.RetryTicked, Page.RetryTicked, failed 1 ]


{-| The open c2, which follows the card of that id: the snapshot has its quote
with this answer.
-}
follower : String -> String -> Snapshot.Card
follower followed value =
    let
        card : Snapshot.Card
        card =
            open "c2"
    in
    { card | follows = Just { card = followed, question = "Which port?", answer = value } }


{-| c2 quotes the question and this answer; "" for the question alone.
-}
quoteReads : String -> Page.Model -> Expect.Expectation
quoteReads value =
    viewing
        >> Query.find [ Selector.id "card-c2" ]
        >> Expect.all
            [ Query.find [ dataPart "follows-question" ] >> Query.has [ Selector.exactText "Which port?" ]
            , if value == "" then
                Query.findAll [ dataPart "follows-answer" ] >> Query.count (Expect.equal 0)

              else
                Query.find [ dataPart "follows-answer" ] >> Query.has [ Selector.exactText value ]
            ]


{-| c3 was picked in another tab, and is the card the snapshot would undo.
-}
elsewhere : Page.Model
elsewhere =
    loadedWith (Just "c3") [ open "c1", open "c2", answered "c3" "9090" ]


{-| How many ticks it takes until one sends something, and what it sends; gives
up after 20.
-}
ticksToSend : Page.Model -> ( Int, List Requests.Request )
ticksToSend model =
    tickFrom 1 model


tickFrom : Int -> Page.Model -> ( Int, List Requests.Request )
tickFrom n model =
    let
        requests : List Requests.Request
        requests =
            Main.requestsFor model Page.RetryTicked
    in
    if List.isEmpty requests && n < 20 then
        tickFrom (n + 1) (apply [ Page.RetryTicked ] model)

    else
        ( n, requests )


{-| The page after its wait ended and the change was sent again.
-}
untilSent : Page.Model -> Page.Model
untilSent model =
    apply (List.repeat (Tuple.first (ticksToSend model)) Page.RetryTicked) model


{-| The page after the first change's attempts 1 to n failed this way.
-}
failedAttempts : Int -> Change.Reply -> Page.Model -> Page.Model
failedAttempts n reply model =
    let
        after : Page.Model
        after =
            apply [ TestPage.changeReplied "page-1:1" reply ] model
    in
    if n <= 1 then
        after

    else
        failedAttempts (n - 1) reply (untilSent after)
