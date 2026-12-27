module SyncTest exposing (suite)

{-| The queue of the owner's changes, driven through the page: what is sent and
when, what a card shows meanwhile, and the line at the bottom left of the window.
-}

import Api
import Board exposing (Status(..))
import Dict
import Expect
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "the queue of changes"
        [ describe "a change shows on its card at once, is sent, and focus moves on"
            (List.map changeRow
                [ { name = "an option clicked", msgs = [ Main.AnswerPressed "c1" "9090" ], want = answer 1 "c1" "9090", state = "answered, picked" }
                , { name = "an option keyed", msgs = [ Main.OptionKeyed "c1" "9090" ], want = answer 1 "c1" "9090", state = "answered, picked" }
                , { name = "a typed answer used", msgs = [ Main.TypedChanged "c1" "keep it", Main.TypedUsed "c1" ], want = answer 1 "c1" "keep it", state = "answered, typed" }
                , { name = "Later clicked", msgs = [ Main.LaterPressed "c1" ], want = Api.laterRequest "page-1" "page-1:1" "c1", state = "parked" }
                , { name = "Park keyed", msgs = [ Main.ParkKeyed "c1" ], want = Api.laterRequest "page-1" "page-1:1" "c1", state = "parked" }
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
                apply [ pick "c1", Main.AnswerPressed "c1" "9090" ] start
                    |> pickedOption "c1" "9090 ✓"
        , test "the title, the stack's count and its send button count the pick at once" <|
            \_ ->
                apply [ pick "c1" ] start
                    |> Expect.all
                        [ Main.document >> .title >> Expect.equal "(2) docket"
                        , headerCount "1/3"
                        , sendShows (ready "Send 1 answer")
                        ]
        , test "the wait after the nth failed attempt doubles from 1 s to 10 s" <|
            \_ ->
                List.map Sync.retryWait [ 1, 2, 3, 4, 5, 6, 9 ]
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
                    |> failedAttempts 3 Sync.Failed
                    |> untilSent
                    |> apply [ landed 1 2, failed 2 ]
                    |> ticksToSend
                    |> Expect.equal ( 1, [ answer 2 "c2" "8080" ] )
        , test "a tick sends nothing with an empty queue or while an attempt is out" <|
            \_ ->
                [ start, apply [ pick "c1" ] start ]
                    |> List.map (\m -> Main.requestsFor m Main.RetryTicked)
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
                , { name = "counts down each second", msgs = thirdFailure ++ [ Main.RetryTicked ], want = Just "No connection: 1 change waits to send. Retrying in 3 s." }
                , { name = "says sending again once the wait ends", msgs = [ pick "c1", failed 1, Main.RetryTicked ], want = Just "Sending 1 change…" }
                , { name = "is gone once the queue is empty", msgs = [ pick "c1", landed 1 2 ], want = Nothing }
                ]
            )
        , test "a pick whose reply was lost lands on the resend and loses its mark" <|
            \_ ->
                apply [ pick "c1", failed 1 ] start
                    |> Expect.all
                        [ cardShows "c1" "answered, picked" 1
                        , \m -> Main.requestsFor m Main.RetryTicked |> Expect.equal [ answer 1 "c1" "8080" ]
                        , apply [ Main.RetryTicked, landed 1 2 ] >> cardShows "c1" "answered, picked" 0
                        , apply [ Main.RetryTicked, landed 1 2 ] >> syncLine Nothing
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
                            >> viewOf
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
                , { name = "a typed answer not yet taken is quoted", cards = [ open "c1", follower "c1" "" ], msgs = [ Main.TypedChanged "c1" "keep it", Main.TypedUsed "c1" ], quoted = "keep it" }
                , { name = "a pick docket took is quoted before the board shows it", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1", landed 1 2 ], quoted = "8080" }
                , { name = "a card shown as sent before the board shows it keeps its answer quoted", cards = [ open "c1", follower "c1" "" ], msgs = [ pick "c1", send, landed 1 2, landed 2 3 ], quoted = "8080" }
                , { name = "a changed answer not yet taken replaces the quoted one", cards = [ answered "c1" "9090", follower "c1" "9090" ], msgs = [ pick "c1" ], quoted = "8080" }
                , { name = "a card set aside loses the quoted answer", cards = [ answered "c1" "8080", follower "c1" "8080" ], msgs = [ Main.LaterPressed "c1" ], quoted = "" }
                , { name = "a pick being undone loses the quoted answer"
                  , cards = [ open "c1", follower "c1" "" ]
                  , msgs = [ pick "c1", landed 1 2, Main.BoardChanged Nothing (boardOf 2 (Just "c1") [ answered "c1" "8080", follower "c1" "8080" ]), Main.UndoKeyed ]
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
                                |> viewOf
                                |> Query.find [ Selector.id "card-c1" ]
                                |> Query.findAll [ dataPart "refused" ]
                                |> Query.count (Expect.equal want)
                )
                [ { name = "stays when the board changes", msgs = [ changes 2 [ open "c1" ] ], want = 1 }
                , { name = "stays through a change on another card", msgs = [ pick "c2" ], want = 1 }
                , { name = "goes with the owner's next pick on the card", msgs = [ pick "c1" ], want = 0 }
                , { name = "goes when the owner puts the card off", msgs = [ Main.LaterPressed "c1" ], want = 0 }
                , { name = "goes once the card has left the board", msgs = [ whole 2 [ open "c2" ], whole 3 [ open "c1", open "c2" ] ], want = 0 }
                ]
            )
        , describe "a refused typed answer goes back in its field"
            (List.map
                (\{ name, typedSince, want } ->
                    test name <|
                        \_ ->
                            apply ([ Main.TypedChanged "c1" "keep it", Main.TypedUsed "c1" ] ++ typedSince ++ [ refused 1 "thread c1 already sent" ]) start
                                |> viewOf
                                |> Query.find [ Selector.id "card-c1" ]
                                |> Query.find [ Selector.tag "textarea" ]
                                |> Query.has [ Selector.attribute (Html.Attributes.value want) ]
                )
                [ { name = "when nothing was typed since", typedSince = [], want = "keep it" }
                , { name = "but not over newer typing", typedSince = [ Main.TypedChanged "c1" "newer" ], want = "newer" }
                ]
            )
        , describe "Undo"
            [ test "takes back a pick made in another tab: sends its card and moves focus there" <|
                \_ ->
                    elsewhere
                        |> Expect.all
                            [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal [ Api.undoRequest "page-1" "page-1:1" "c3" ]
                            , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c3")
                            ]
            , describe "of another tab's pick keeps the card as shown until the reply"
                (List.map
                    (\{ name, msgs, state, unsent } ->
                        test name <|
                            \_ ->
                                apply (Main.UndoKeyed :: msgs) elsewhere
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
                            [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                            , apply [ Main.UndoKeyed ] >> syncLine Nothing
                            ]
            , test "of a change that is out queues behind it, names its card and shows it open" <|
                \_ ->
                    apply [ pick "c1" ] elsewhere
                        |> Expect.all
                            [ \m -> requestsAlong [ Main.UndoKeyed, landed 1 2 ] m |> Expect.equal [ [], [ Api.undoRequest "page-1" "page-1:2" "c1", nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> cardShows "c1" "open" 1
                            , apply [ Main.UndoKeyed ] >> syncLine (Just "Sending 2 changes…")
                            ]
            , describe "of a change that failed and waits removes it and sends nothing"
                (List.map
                    (\{ name, msgs, card, state } ->
                        test name <|
                            \_ ->
                                apply msgs start
                                    |> Expect.all
                                        [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                                        , apply [ Main.UndoKeyed ] >> cardShows card state 0
                                        , apply [ Main.UndoKeyed ] >> syncLine Nothing
                                        , apply [ Main.UndoKeyed ] >> requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                                        ]
                    )
                    [ { name = "a pick", msgs = [ pick "c1", failed 1 ], card = "c1", state = "open" }
                    , { name = "a queued Undo", msgs = [ pick "c1", landed 1 2, Main.UndoKeyed, failed 2 ], card = "c1", state = "answered, picked" }
                    ]
                )
            , test "twice with two changes waiting removes both, newest first, and sends nothing" <|
                \_ ->
                    apply [ pick "c1", pick "c2", failed 1 ] start
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, Main.UndoKeyed ] >> Expect.equal [ [], [] ]
                            , apply [ Main.UndoKeyed ] >> syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , apply [ Main.UndoKeyed, Main.UndoKeyed ] >> syncLine Nothing
                            ]
            , test "of the waiting head lets the next change go at once, its wait starting at 1 s" <|
                \_ ->
                    apply [ pick "c1" ] start
                        |> failedAttempts 3 Sync.Failed
                        |> apply [ Main.UndoKeyed ]
                        |> Expect.all
                            [ \m -> Main.requestsFor m (pick "c2") |> Expect.equal [ answer 2 "c2" "8080" ]
                            , apply [ pick "c2", failed 2 ] >> ticksToSend >> Expect.equal ( 1, [ answer 2 "c2" "8080" ] )
                            ]
            , test "of a change not yet sent removes it and sends nothing" <|
                \_ ->
                    apply [ pick "c1", pick "c2" ] start
                        |> Expect.all
                            [ \m -> requestsAlong [ Main.UndoKeyed, landed 1 2 ] m |> Expect.equal [ [], [ nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> cardShows "c2" "open" 0
                            , apply [ Main.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            ]
            , test "of a landed change the board does not hold yet names that change's card" <|
                \_ ->
                    apply [ pick "c1", landed 1 2 ] elsewhere
                        |> Expect.all
                            [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal [ Api.undoRequest "page-1" "page-1:2" "c1" ]
                            , apply [ Main.UndoKeyed ] >> cardShows "c1" "open" 1
                            ]
            , test "shows the card as it was before the undone change" <|
                \_ ->
                    loadedWith Nothing [ answered "c1" "8080", open "c2" ]
                        |> apply [ Main.AnswerPressed "c1" "9090", Main.UndoKeyed ]
                        |> Expect.all
                            [ pickedOption "c1" "8080 (suggested) ✓"
                            , cardShows "c1" "answered, picked" 1
                            ]
            , test "that has landed still holds over a reply older than it" <|
                \_ ->
                    apply [ pick "c1", Main.UndoKeyed, landed 1 2, landed 2 3, changes 2 [ answered "c1" "8080" ] ] start
                        |> cardShows "c1" "open" 0
            , test "again while the first is queued removes that Undo and sends nothing" <|
                \_ ->
                    apply [ pick "c1" ] elsewhere
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, Main.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [], [ nextBoard ] ]
                            , apply [ Main.UndoKeyed, Main.UndoKeyed ] >> cardShows "c1" "answered, picked" 1
                            , apply [ Main.UndoKeyed, Main.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            , apply [ Main.UndoKeyed, Main.UndoKeyed, Main.UndoKeyed ] >> cardShows "c1" "open" 1
                            ]
            , test "of a pick made over one since refused shows the board's state" <|
                \_ ->
                    apply [ pick "c1", Main.AnswerPressed "c1" "9090", refused 1 "thread c1 was withdrawn", Main.UndoKeyed ] start
                        |> cardShows "c1" "open" 1
            , test "queued behind a pick that is refused is dropped with it" <|
                \_ ->
                    apply [ pick "c1", Main.UndoKeyed ] start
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
                            Decode.decodeValue Main.modelDecoder (Main.encodeModel saved)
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
                    |> Decode.decodeString Sync.decoder
                    |> Result.map (Sync.progress >> Sync.sentence)
                    |> Expect.equal (Ok (Just "Sending 1 change…"))
        , test "a model saved before the queue still decodes" <|
            \_ ->
                """{"page":"page-0","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null}"""
                    |> Decode.decodeString Main.modelDecoder
                    |> Result.map .page
                    |> Expect.equal (Ok "page-0")
        , describe "a restored report's queue"
            [ test "of a saved model is shown as saved and triggers nothing" <|
                \_ ->
                    restored
                        |> Expect.all
                            [ cardShows "c1" "answered, picked" 1
                            , syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , test "of replayed messages is shown as saved and triggers nothing" <|
                \_ ->
                    replayed Nothing [ pick "c1" ]
                        |> Expect.all
                            [ cardShows "c1" "answered, picked" 1
                            , syncLine (Just "Sending 1 change…")
                            , requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , describe "is never sent: the owner's first change discards it and acts as on a fresh page"
                (List.map firstChangeRow
                    [ { name = "a pick on a saved model", page = restored, msg = pick "c2", want = [ answer 1 "c2" "8080" ], line = Just "Sending 1 change…" }
                    , { name = "a pick on replayed messages", page = replayed Nothing [ pick "c1" ], msg = pick "c2", want = [ answer 1 "c2" "8080" ], line = Just "Sending 1 change…" }
                    , { name = "Later on a saved model", page = restored, msg = Main.LaterPressed "c2", want = [ Api.laterRequest "page-1" "page-1:1" "c2" ], line = Just "Sending 1 change…" }
                    , { name = "Undo on a saved model, with none on the board", page = restored, msg = Main.UndoKeyed, want = [], line = Nothing }
                    , { name = "Undo on replayed messages, with none on the board", page = replayed Nothing [ pick "c1" ], msg = Main.UndoKeyed, want = [], line = Nothing }
                    , { name = "Undo on a saved model, with one on the board"
                      , page = savedModel [ pick "c1" ] elsewhere
                      , msg = Main.UndoKeyed
                      , want = [ Api.undoRequest "page-1" "page-1:1" "c3" ]
                      , line = Just "Sending 1 change…"
                      }
                    , { name = "Undo on replayed messages, with one on the board"
                      , page = replayed (Just "c3") [ pick "c1" ]
                      , msg = Main.UndoKeyed
                      , want = [ Api.undoRequest "page-1" "page-1:1" "c3" ]
                      , line = Just "Sending 1 change…"
                      }
                    , { name = "Send on a saved model, with an answer on the board"
                      , page = savedModel [ pick "c1" ] elsewhere
                      , msg = send
                      , want = [ sendRequest 1 ]
                      , line = Just "Sending 1 change…"
                      }
                    , { name = "a pick over a change that had landed"
                      , page = savedModel [ pick "c1", Main.ChangeReplied "page-0:1" (Sync.Landed 2) ] start
                      , msg = pick "c2"
                      , want = [ answer 1 "c2" "8080" ]
                      , line = Just "Sending 1 change…"
                      }
                    ]
                )
            , test "leaves no pick history for a later Undo" <|
                \_ ->
                    restored
                        |> apply [ Main.BoardChanged Nothing (boardOf 2 (Just "c1") [ answered "c1" "8080", open "c2" ]), Main.UndoKeyed ]
                        |> cardShows "c1" "answered, picked" 1
            , test "shows a saved Send as sending and never sends it" <|
                \_ ->
                    savedModel [ send, Main.ChangeReplied "page-0:1" Sync.Failed ] twoAnswered
                        |> Expect.all
                            [ sendShows (sending "Sending 2 answers…")
                            , unsentText "c1" (Just "Sending")
                            , requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , test "of replayed messages shows a Send as sending and never sends it" <|
                \_ ->
                    replayed Nothing [ send ]
                        |> Expect.all
                            [ sendShows (sending "Sending 1 answer…")
                            , unsentText "c3" (Just "Sending")
                            , requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                            ]
            , test "shows a saved send refusal" <|
                \_ ->
                    savedModel [ send, Main.ChangeReplied "page-0:1" (Sync.Refused "nothing to send") ] twoAnswered
                        |> sendRefusals [ "Not sent: nothing to send" ]
            ]
        , sendSuite
        , storageSuite
        , messageSuite
        ]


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
                , { name = "s keyed", msg = Main.SendKeyed "s1" }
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
                apply [ pick "c1", Main.AnswerPressed "c1" "9090", send ] start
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
                  , before = [ pick "c1", Main.AnswerPressed "c1" "9090", send, refused 1 "thread c1 was busy" ]
                  , reply = refused 2 "thread c1 was withdrawn"
                  , want = [ nextBoard ]
                  , button = nothingAnswered
                  , line = Nothing
                  , refusals = [ "Not applied: thread c1 was withdrawn" ]
                  }
                , { name = "when another change is queued ahead of it"
                  , before = [ pick "c1", Main.LaterPressed "c2", send ]
                  , reply = refused 1 "thread c1 was withdrawn"
                  , want = [ Api.laterRequest "page-1" "page-1:2" "c2", nextBoard ]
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
                [ { name = "when its only answer has a queued Later", before = [ Main.LaterPressed "c1" ], msg = send, line = Just "Sending 1 change…" }
                , { name = "when the button is pressed again while it sends", before = [ send ], msg = send, line = Just "Sending 1 change…" }
                , { name = "when s is keyed while it sends", before = [ send ], msg = Main.SendKeyed "s1", line = Just "Sending 1 change…" }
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
                , { name = "until Undo removes it before any attempt", page = apply [ pick "c1", send, Main.UndoKeyed ] start, locked = [], enabled = [ "c1", "c2", "c3" ] }
                ]
            )
        , describe "a message for a card it takes does nothing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply (Main.TypedChanged "c1" "keep it" :: row.before ++ [ Main.CardFocused "c1" ]) twoAnswered
                                |> Expect.all
                                    [ \m -> Main.requestsFor m row.msg |> Expect.equal []
                                    , apply [ row.msg ] >> syncLine (Just row.line)
                                    , apply [ row.msg ] >> pickedOption "c1" "8080 (suggested) ✓"
                                    , apply [ row.msg ] >> unsentText "c1" (Just "Sending")
                                    , apply [ row.msg ] >> .focused >> Expect.equal (Just "c1")
                                    , apply [ row.msg ] >> .typed >> Dict.get "c1" >> Expect.equal (Just "keep it")
                                    ]
                )
                [ { name = "an option clicked", before = [ send ], msg = Main.AnswerPressed "c1" "9090", line = "Sending 1 change…" }
                , { name = "an option keyed", before = [ send ], msg = Main.OptionKeyed "c1" "9090", line = "Sending 1 change…" }
                , { name = "Later clicked", before = [ send ], msg = Main.LaterPressed "c1", line = "Sending 1 change…" }
                , { name = "Park keyed", before = [ send ], msg = Main.ParkKeyed "c1", line = "Sending 1 change…" }
                , { name = "Use clicked on typed text", before = [ send ], msg = Main.TypedUsed "c1", line = "Sending 1 change…" }
                , { name = "Enter keyed on typed text", before = [ send ], msg = Main.TypedKeyed "c1", line = "Sending 1 change…" }
                , { name = "an option clicked while it is queued behind another change", before = [ pick "c3", send ], msg = Main.AnswerPressed "c1" "9090", line = "Sending 2 changes…" }
                , { name = "an option clicked while it waits to be sent again", before = [ send, failed 1 ], msg = Main.AnswerPressed "c1" "9090", line = "No connection: 1 change waits to send. Retrying in 1 s." }
                ]
            )
        , test "saved in a restored report leaves its cards to be picked, and the pick discards it" <|
            \_ ->
                savedModel [ send ] twoAnswered
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Main.AnswerPressed "c1" "9090") |> Expect.equal [ answer 1 "c1" "9090" ]
                        , apply [ Main.AnswerPressed "c1" "9090" ] >> pickedOption "c1" "9090 ✓"
                        , apply [ Main.AnswerPressed "c1" "9090" ] >> unsentText "c1" (Just "Not sent yet")
                        , apply [ Main.AnswerPressed "c1" "9090" ] >> unsentText "c2" Nothing
                        , apply [ Main.AnswerPressed "c1" "9090" ] >> sendShows (ready "Send 2 answers")
                        ]
        , test "of one stack leaves another stack's button to be pressed" <|
            \_ ->
                apply [ send ] twoStacks
                    |> Expect.all
                        [ stackSendShows "s1" (sending "Sending 1 answer…")
                        , stackSendShows "s2" (ready "Send 1 answer")
                        , \m -> Main.requestsFor (apply [ landed 1 2 ] m) (Main.SendPressed "s2") |> Expect.equal [ Api.sendRequest "page-1" "page-1:2" "s2" ]
                        ]
        , test "whose reply was lost is sent again with its id, and the cards then show sent" <|
            \_ ->
                apply [ send, failed 1 ] twoAnswered
                    |> Expect.all
                        [ sendShows (sending "Sending 2 answers…")
                        , \m -> Main.requestsFor m Main.RetryTicked |> Expect.equal [ sendRequest 1 ]
                        , apply [ Main.RetryTicked, landed 1 2 ] >> cardsGone [ "c1", "c2" ]
                        , apply [ Main.RetryTicked, landed 1 2 ] >> sendShows nothingAnswered
                        , apply [ Main.RetryTicked, landed 1 2 ] >> syncLine Nothing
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
                    |> viewOf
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
                apply [ send, refused 1 "nothing to send", Main.SendPressed "s2" ] twoStacks
                    |> sendRefusals [ "Not sent: nothing to send" ]
        , describe "Undo"
            [ test "of a Send behind a pick removes it, sends nothing for it and leaves the focus" <|
                \_ ->
                    apply [ pick "c1", send ] start
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [ nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> sendShows (ready "Send 1 answer")
                            , apply [ Main.UndoKeyed ] >> unsentText "c1" (Just "Not sent yet")
                            , apply [ Main.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                            , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c2")
                            ]
            , test "of a Send behind a pick that waits to be sent again removes it" <|
                \_ ->
                    apply [ pick "c1", send, failed 1 ] start
                        |> Expect.all
                            [ apply [ Main.UndoKeyed ] >> sendShows (ready "Send 1 answer")
                            , apply [ Main.UndoKeyed ] >> syncLine (Just "No connection: 1 change waits to send. Retrying in 1 s.")
                            , apply [ Main.UndoKeyed ] >> requestsAlong [ Main.RetryTicked, landed 1 2 ] >> Expect.equal [ [ answer 1 "c1" "8080" ], [ nextBoard ] ]
                            ]
            , describe "with only a Send that cannot be taken back does nothing"
                (List.map
                    (\{ name, boardUndo, msgs, line } ->
                        test name <|
                            \_ ->
                                loadedWith boardUndo [ answered "c1" "8080", open "c2" ]
                                    |> apply (Main.CardFocused "c2" :: msgs)
                                    |> Expect.all
                                        [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                                        , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c2")
                                        , apply [ Main.UndoKeyed ] >> syncLine line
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
                            [ requestsAlong [ Main.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [ Api.undoRequest "page-1" "page-1:2" "c3", nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c3")
                            ]
            , test "past a Send waiting to be sent again takes back the board's undo card when the Send does not take it" <|
                \_ ->
                    loadedWith (Just "c3") [ answered "c1" "8080", open "c2", laterCard "c3" ]
                        |> apply [ send, failed 1 ]
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, Main.RetryTicked, landed 1 2 ] >> Expect.equal [ [], [ sendRequest 1 ], [ Api.undoRequest "page-1" "page-1:2" "c3", nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c3")
                            , apply [ Main.UndoKeyed ] >> unsentText "c1" (Just "Sending")
                            ]
            , test "takes back a pick made while a Send waits to be sent again, then nothing" <|
                \_ ->
                    apply [ send, failed 1, pick "c3" ] twoAnswered
                        |> Expect.all
                            [ apply [ Main.UndoKeyed ] >> cardShows "c3" "open" 0
                            , apply [ Main.UndoKeyed, Main.UndoKeyed ] >> sendShows (sending "Sending 2 answers…")
                            , requestsAlong [ Main.UndoKeyed, Main.UndoKeyed, Main.RetryTicked, landed 1 2 ] >> Expect.equal [ [], [], [ sendRequest 1 ], [ nextBoard ] ]
                            ]
            , test "past a Send in flight takes back the newest change on a card it does not take" <|
                \_ ->
                    apply [ Main.LaterPressed "c2", landed 1 2, pick "c1", landed 2 3, send ] start
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, landed 3 4 ] >> Expect.equal [ [], [ Api.undoRequest "page-1" "page-1:4" "c2", nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> .focused >> Expect.equal (Just "c2")
                            , apply [ Main.UndoKeyed ] >> cardShows "c2" "open" 1
                            ]
            , test "past a Send in flight takes back the later of two changes on cards it does not take" <|
                \_ ->
                    apply [ Main.LaterPressed "c2", landed 1 2, Main.LaterPressed "c3", landed 2 3, pick "c1", landed 3 4, send, Main.UndoKeyed ] start
                        |> .focused
                        |> Expect.equal (Just "c3")
            , test "takes back a pick made while a Send is in flight, then nothing" <|
                \_ ->
                    apply [ send, pick "c3" ] twoAnswered
                        |> Expect.all
                            [ requestsAlong [ Main.UndoKeyed, Main.UndoKeyed, landed 1 2 ] >> Expect.equal [ [], [], [ nextBoard ] ]
                            , apply [ Main.UndoKeyed ] >> cardShows "c3" "open" 0
                            , apply [ Main.UndoKeyed, Main.UndoKeyed ] >> sendShows (sending "Sending 2 answers…")
                            ]
            ]
        ]


{-| The queue kept across a reload: what each step writes to the page's storage,
and what a page that finds it there does. The page of the earlier load is
page-1, the reloaded one page-2.
-}
storageSuite : Test
storageSuite =
    describe "the changes not yet sent are kept across a reload"
        [ describe "what a step writes to storage"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            writesOf row.msg row.page
                                |> Expect.equal row.want
                )
                [ { name = "a pick is added", page = start, msg = pick "c1", want = [ "add page-1:1" ] }
                , { name = "a pick queued behind another is added", page = apply [ pick "c1" ] start, msg = pick "c2", want = [ "add page-1:2" ] }
                , { name = "a Send is added", page = twoAnswered, msg = send, want = [ "add page-1:1" ] }
                , { name = "an Undo of a change that is out is added", page = apply [ pick "c1" ] start, msg = Main.UndoKeyed, want = [ "add page-1:2" ] }
                , { name = "a change that landed is removed", page = apply [ pick "c1" ] start, msg = landed 1 2, want = [ "remove page-1:1" ] }
                , { name = "a refused change is removed", page = apply [ pick "c1" ] start, msg = refused 1 "thread c1 was withdrawn", want = [ "remove page-1:1" ] }
                , { name = "a failed attempt writes nothing", page = apply [ pick "c1" ] start, msg = failed 1, want = [] }
                , { name = "a resend writes nothing", page = apply [ pick "c1", failed 1 ] start, msg = Main.RetryTicked, want = [] }
                , { name = "Undo removes a queued change", page = apply [ pick "c1", pick "c2" ] start, msg = Main.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "Undo removes a change waiting to be sent again", page = apply [ pick "c1", failed 1 ] start, msg = Main.UndoKeyed, want = [ "remove page-1:1" ] }
                , { name = "Undo passes over a newer Notify and removes the pick before it", page = apply [ pick "c1", pick "c2", notify ] start, msg = Main.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "Undo leaves a Notify that is the only change", page = apply [ notify, failed 1 ] start, msg = Main.UndoKeyed, want = [] }
                , { name = "a refusal removes the Undo it drops too"
                  , page = apply [ pick "c1", Main.UndoKeyed ] start
                  , msg = refused 1 "thread c1 was withdrawn"
                  , want = [ "remove page-1:1", "remove page-1:2" ]
                  }
                , { name = "a refusal removes the Send it leaves with no card"
                  , page = apply [ pick "c1", send ] start
                  , msg = refused 1 "thread c1 was withdrawn"
                  , want = [ "remove page-1:1", "remove page-1:2" ]
                  }
                , { name = "a refusal replaces the Send that loses its card"
                  , page = apply [ pick "c1", pick "c2", send ] start
                  , msg = refused 1 "thread c1 was withdrawn"
                  , want = [ "remove page-1:1", "replace page-1:3" ]
                  }
                , { name = "a close is added", page = withClosable, msg = close, want = [ "add page-1:1" ] }
                , { name = "a second press of Close tab writes nothing", page = apply [ close ] withClosable, msg = close, want = [] }
                , { name = "Undo leaves a close that is the only change", page = apply [ close, failed 1 ] withClosable, msg = Main.UndoKeyed, want = [] }
                , { name = "Undo passes over a newer close and removes the pick before it", page = apply [ pick "c1", pick "c2", close ] withClosable, msg = Main.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "a tick on a restored report writes nothing", page = restored, msg = Main.RetryTicked, want = [] }
                , { name = "Undo on a restored report removes none of its saved changes", page = restored, msg = Main.UndoKeyed, want = [] }
                , { name = "a pick on a restored report adds only itself", page = restored, msg = pick "c2", want = [ "add page-1:1" ] }
                ]
            )
        , test "restoring a report writes nothing" <|
            \_ ->
                Sync.writes Fixtures.fresh.sync restored.sync
                    |> Expect.equal []
        , test "a pick made before a reload is shown as not sent after it" <|
            \_ ->
                reloadAfter [ pick "c1", failed 1 ] start
                    |> apply [ whole 1 [ open "c1", open "c2" ], failed 1 ]
                    |> Expect.all
                        [ cardShows "c1" "answered, picked" 1
                        , pickedOption "c1" "8080 (suggested) ✓"
                        , \m -> Main.requestsFor m Main.RetryTicked |> Expect.equal [ resent 1 "c1" "8080" ]
                        ]
        , test "a pick kept across a reload loses its mark and leaves storage once it lands" <|
            \_ ->
                reloadAfter [ pick "c1", failed 1 ] start
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ writesOf (landed 1 2) >> Expect.equal [ "remove page-1:1" ]
                        , apply [ landed 1 2 ] >> cardShows "c1" "answered, picked" 0
                        , apply [ landed 1 2 ] >> syncLine Nothing
                        ]
        , test "a typed answer and a Later come back as they were" <|
            \_ ->
                reloadAfter [ Main.TypedChanged "c1" "keep it", Main.TypedUsed "c1", Main.LaterPressed "c2" ] start
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ cardShows "c1" "answered, typed" 1
                        , cardShows "c2" "parked" 1
                        , syncLine (Just "Sending 2 changes…")
                        ]
        , test "a Send that lost a refused pick's card comes back without it" <|
            \_ ->
                reloadAfter [ pick "c1", pick "c2", send, refused 1 "thread c1 was withdrawn" ] start
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ sendShows (sending "Sending 1 answer…")
                        , unsentText "c1" Nothing
                        , unsentText "c2" (Just "Sending")
                        ]
        , describe "on load, the page sends the oldest stored change with its stored id and fetches the board"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.requestsFor (reloaded row.unsent) Main.Started
                                |> Expect.equal row.want
                )
                [ { name = "one of two stored", unsent = stored [ storedPick 1 "c1" "8080", storedPick 2 "c2" "8080" ], want = [ resent 1 "c1" "8080", firstBoard, firstBacklog ] }
                , { name = "with nothing stored", unsent = Nothing, want = [ firstBoard, firstBacklog ] }
                , { name = "with an empty list stored", unsent = stored [], want = [ firstBoard, firstBacklog ] }
                , { name = "with text that is not JSON stored", unsent = Just "[{", want = [ firstBoard, firstBacklog ] }
                , { name = "with a value that is not a list stored", unsent = Just "{\"id\":\"page-1:1\"}", want = [ firstBoard, firstBacklog ] }
                , { name = "skipping entries that are no change"
                  , unsent = stored [ Encode.object [ ( "id", Encode.string "page-1:9" ) ], Encode.int 7, storedPick 1 "c1" "8080" ]
                  , want = [ resent 1 "c1" "8080", firstBoard, firstBacklog ]
                  }
                ]
            )
        , test "stored changes are sent first, in order, and new ones queue behind them with the new page's ids" <|
            \_ ->
                reloaded (stored [ storedPick 1 "c1" "8080", storedPick 2 "c2" "8080" ])
                    |> requestsAlong [ whole 1 [ open "c1", open "c2", open "c3" ], pick "c3", landed 1 2, landed 2 3 ]
                    |> Expect.equal
                        [ []
                        , []
                        , [ resent 2 "c2" "8080", Api.boardRequest "page-2" 1 Nothing ]
                        , [ Api.answerRequest "page-2" "page-2:1" "c3" "8080", Api.boardRequest "page-2" 1 Nothing ]
                        ]
        , test "a stored Send shows as sending and locks its cards" <|
            \_ ->
                reloaded (stored [ storedSend 1 [ "c1", "c2" ] ])
                    |> apply [ whole 1 [ answered "c1" "8080", answered "c2" "9090", open "c3" ] ]
                    |> Expect.all
                        [ sendShows (sending "Sending 2 answers…")
                        , unsentText "c1" (Just "Sending")
                        , controls Locked "c1"
                        , controls Locked "c2"
                        , controls Enabled "c3"
                        ]
        , test "Undo removes a stored change that is still queued" <|
            \_ ->
                reloaded (stored [ storedPick 1 "c1" "8080", storedPick 2 "c2" "8080" ])
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ writesOf Main.UndoKeyed >> Expect.equal [ "remove page-1:2" ]
                        , apply [ Main.UndoKeyed ] >> cardShows "c2" "open" 0
                        , apply [ Main.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                        ]
        , test "Undo takes back a stored change that is out" <|
            \_ ->
                reloaded (stored [ storedPick 1 "c1" "8080" ])
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ apply [ Main.UndoKeyed ] >> cardShows "c1" "open" 1
                        , requestsAlong [ Main.UndoKeyed, landed 1 2 ]
                            >> Expect.equal [ [], [ Api.undoRequest "page-2" "page-2:1" "c1", Api.boardRequest "page-2" 1 Nothing ] ]
                        ]
        , test "a page restoring a report ignores the stored changes, also when the report fails to load" <|
            \_ ->
                Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = stored [ storedPick 1 "c1" "8080" ], touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ Api.reportFetchRequest "page-2" "r1" ]
                        , syncLine Nothing
                        , apply [ Main.ReportLoaded (Err "no such report") ] >> (\m -> Main.requestsFor m Main.Started) >> Expect.equal [ firstBoard, firstBacklog ]
                        ]
        , describe "a stored change that is refused"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloaded row.unsent
                                |> apply row.msgs
                                |> .notice
                                |> Expect.equal row.want
                )
                [ { name = "after the board, its card gone, says why in the page notice"
                  , unsent = stored [ storedPick 1 "c1" "8080" ]
                  , msgs = [ whole 1 [ open "c2" ], refused 1 "thread c1 was withdrawn" ]
                  , want = Just "Not applied: thread c1 was withdrawn"
                  }
                , { name = "before the board, its card gone, says why in the page notice"
                  , unsent = stored [ storedPick 1 "c1" "8080" ]
                  , msgs = [ refused 1 "thread c1 was withdrawn", whole 1 [ open "c2" ] ]
                  , want = Just "Not applied: thread c1 was withdrawn"
                  }
                , { name = "with its card withdrawn on the board says why in the page notice"
                  , unsent = stored [ storedPick 1 "c1" "8080" ]
                  , msgs = [ whole 1 [ withdrawnCard "c1", open "c2" ], refused 1 "thread c1 was withdrawn" ]
                  , want = Just "Not applied: thread c1 was withdrawn"
                  }
                , { name = "says why once, however many boards follow"
                  , unsent = stored [ storedPick 1 "c1" "8080" ]
                  , msgs = [ refused 1 "thread c1 was withdrawn", whole 1 [ open "c2" ], changes 2 [ open "c2" ], whole 3 [ open "c2" ] ]
                  , want = Just "Not applied: thread c1 was withdrawn"
                  }
                , { name = "is followed by a further one's reason, after the board"
                  , unsent = stored [ storedPick 1 "c1" "8080", storedPick 2 "c2" "8080" ]
                  , msgs = [ whole 1 [ open "c3" ], refused 1 "thread c1 was withdrawn", refused 2 "thread c2 was withdrawn" ]
                  , want = Just "Not applied: thread c1 was withdrawn · Not applied: thread c2 was withdrawn"
                  }
                , { name = "is followed by a further one's reason, before the board"
                  , unsent = stored [ storedPick 1 "c1" "8080", storedPick 2 "c2" "8080" ]
                  , msgs = [ refused 1 "thread c1 was withdrawn", refused 2 "thread c2 was withdrawn", whole 1 [ open "c3" ] ]
                  , want = Just "Not applied: thread c1 was withdrawn · Not applied: thread c2 was withdrawn"
                  }
                , { name = "as a Send, after the board, its stack gone, says why in the page notice"
                  , unsent = stored [ storedSend 1 [ "c1" ] ]
                  , msgs = [ whole 1 [ sentCard "c1" ], refused 1 "nothing to send" ]
                  , want = Just "Not applied: nothing to send"
                  }
                , { name = "as a Send, before the board, its stack gone, says why in the page notice"
                  , unsent = stored [ storedSend 1 [ "c1" ] ]
                  , msgs = [ refused 1 "nothing to send", whole 1 [ sentCard "c1" ] ]
                  , want = Just "Not applied: nothing to send"
                  }
                ]
            )
        , describe "a stored pick refused with its card on the board says why on the card only"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloaded (stored [ storedPick 1 "c1" "8080" ])
                                |> apply row.msgs
                                |> Expect.all
                                    [ .notice >> Expect.equal Nothing
                                    , viewOf
                                        >> Query.find [ Selector.id "card-c1" ]
                                        >> Query.find [ dataPart "refused" ]
                                        >> Query.has [ Selector.exactText "Not applied: thread c1 was busy" ]
                                    ]
                )
                [ { name = "when the reply follows the board", msgs = [ whole 1 [ open "c1" ], refused 1 "thread c1 was busy" ] }
                , { name = "when the reply comes before the board", msgs = [ refused 1 "thread c1 was busy", whole 1 [ open "c1" ] ] }
                ]
            )
        , describe "a stored Send refused with its stack on the board says why by the button only"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloaded (stored [ storedSend 1 [ "c1" ] ])
                                |> apply row.msgs
                                |> Expect.all
                                    [ .notice >> Expect.equal Nothing
                                    , sendRefusals [ "Not sent: nothing to send" ]
                                    ]
                )
                [ { name = "when the reply follows the board", msgs = [ whole 1 [ answered "c1" "8080" ], refused 1 "nothing to send" ] }
                , { name = "when the reply comes before the board", msgs = [ refused 1 "nothing to send", whole 1 [ answered "c1" "8080" ] ] }
                ]
            )
        , test "a change made on this page and refused after its card left leaves no page notice" <|
            \_ ->
                reloaded Nothing
                    |> apply
                        [ whole 1 [ open "c1" ]
                        , pick "c1"
                        , changes 2 [ withdrawnCard "c1" ]
                        , Main.ChangeReplied "page-2:1" (Sync.Refused "thread c1 was withdrawn")
                        ]
                    |> .notice
                    |> Expect.equal Nothing
        ]


{-| A page loaded anew that found this in storage.
-}
reloaded : Maybe String -> Main.Model
reloaded unsent =
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = unsent, touch = False, connection = Fixtures.connection }
        |> Tuple.first


{-| The page reloaded after these messages, finding what their writes left.
-}
reloadAfter : List Main.Msg -> Main.Model -> Main.Model
reloadAfter msgs model =
    reloaded (stored (storageAfter msgs model []))


storageAfter : List Main.Msg -> Main.Model -> List Encode.Value -> List Encode.Value
storageAfter msgs model held =
    case msgs of
        [] ->
            held

        msg :: rest ->
            let
                next : Main.Model
                next =
                    apply [ msg ] model
            in
            storageAfter rest next (List.foldl Fixtures.storageWrite held (Sync.writes model.sync next.sync))


{-| The writes a message sets off, as "add <id>", "replace <id>" or
"remove <id>", sorted.
-}
writesOf : Main.Msg -> Main.Model -> List String
writesOf msg model =
    let
        named : Decode.Decoder String
        named =
            Decode.oneOf
                [ Decode.map (\id -> "add " ++ id) (Decode.at [ "add", "id" ] Decode.string)
                , Decode.map (\id -> "replace " ++ id) (Decode.at [ "replace", "id" ] Decode.string)
                , Decode.map (\id -> "remove " ++ id) (Decode.field "remove" Decode.string)
                ]
    in
    Sync.writes model.sync (apply [ msg ] model).sync
        |> List.map (\value -> Decode.decodeValue named value |> Result.withDefault (Encode.encode 0 value))
        |> List.sort


stored : List Encode.Value -> Maybe String
stored =
    Encode.list identity >> Encode.encode 0 >> Just


storedPick : Int -> String -> String -> Encode.Value
storedPick n card value =
    storedChange n
        card
        [ ( "type", Encode.string "pick" ), ( "answer", Encode.string value ) ]
        { status = Answered, answer = value }


storedSend : Int -> List String -> Encode.Value
storedSend n cards =
    storedChange n
        ""
        [ ( "type", Encode.string "send" ), ( "session", Encode.string "s1" ), ( "cards", Encode.list Encode.string cards ) ]
        { status = Open, answer = "" }


{-| A change of page-1 as storage holds it, made on an open card.
-}
storedChange : Int -> String -> List ( String, Encode.Value ) -> Sync.Shown -> Encode.Value
storedChange n card action shows =
    let
        shown : Sync.Shown -> Encode.Value
        shown s =
            Encode.object [ ( "status", Board.encodeStatus s.status ), ( "answer", Encode.string s.answer ) ]
    in
    Encode.object
        [ ( "id", Encode.string ("page-1:" ++ String.fromInt n) )
        , ( "card", Encode.string card )
        , ( "action", Encode.object action )
        , ( "before", shown { status = Open, answer = "" } )
        , ( "shows", shown shows )
        ]


{-| The reloaded page's send of page-1's nth change, a pick.
-}
resent : Int -> String -> String -> Api.Request
resent n card value =
    Api.answerRequest "page-2" ("page-1:" ++ String.fromInt n) card value


firstBoard : Api.Request
firstBoard =
    Api.boardRequest "page-2" 0 Nothing


firstBacklog : Api.Request
firstBacklog =
    Api.backlogRequest "page-2"


type alias SendButton =
    { state : String, label : String, enabled : Bool }


sending : String -> SendButton
sending label =
    { state = "sending", label = label, enabled = False }


ready : String -> SendButton
ready label =
    { state = "with answers", label = label, enabled = True }


nothingAnswered : SendButton
nothingAnswered =
    { state = "nothing answered", label = "Send 0 answers", enabled = False }


sendShows : SendButton -> Main.Model -> Expect.Expectation
sendShows want =
    viewOf >> Query.find [ dataPiece "send" ] >> isSendButton want


stackSendShows : String -> SendButton -> Main.Model -> Expect.Expectation
stackSendShows session want =
    viewOf
        >> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]
        >> Query.find [ dataPiece "send" ]
        >> isSendButton want


isSendButton : SendButton -> Query.Single Main.Msg -> Expect.Expectation
isSendButton want =
    Expect.all
        [ Query.has [ dataState want.state ]
        , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.exactText want.label ]
        , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.disabled (not want.enabled) ]
        ]


{-| The refusal lines of every send button, in page order.
-}
sendRefusals : List String -> Main.Model -> Expect.Expectation
sendRefusals want model =
    let
        lines : Query.Multiple Main.Msg
        lines =
            viewOf model
                |> Query.findAll [ dataPart "refused" ]
    in
    lines
        |> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\i line -> Query.index i >> Query.has [ Selector.exactText line ]) want
            )


unsentText : String -> Maybe String -> Main.Model -> Expect.Expectation
unsentText cardId want model =
    let
        found : Query.Multiple Main.Msg
        found =
            viewOf model
                |> Query.find [ Selector.id ("card-" ++ cardId) ]
                |> Query.findAll [ dataPart "unsent" ]
    in
    case want of
        Just line ->
            found
                |> Expect.all
                    [ Query.count (Expect.equal 1)
                    , Query.index 0 >> Query.has [ Selector.exactText line ]
                    ]

        Nothing ->
            found |> Query.count (Expect.equal 0)


type Controls
    = Locked
    | Enabled


{-| Of a card's two options, Later button, answer field and Use button, all are
disabled or none is.
-}
controls : Controls -> String -> Main.Model -> Expect.Expectation
controls want cardId =
    let
        disabled : Int
        disabled =
            case want of
                Locked ->
                    5

                Enabled ->
                    0
    in
    -- An answered card draws its controls only while the owner is on it.
    apply [ Main.CardFocused cardId ]
        >> viewOf
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 4)
            , Query.findAll [ Selector.tag "textarea" ] >> Query.count (Expect.equal 1)
            , Query.findAll [ Selector.disabled True ] >> Query.count (Expect.equal disabled)
            ]


{-| Of c1 and c2, the page draws all but these.
-}
cardsGone : List String -> Main.Model -> Expect.Expectation
cardsGone gone =
    viewOf
        >> Expect.all (List.map (drawnUnless gone) [ "c1", "c2" ])


drawnUnless : List String -> String -> Query.Single Main.Msg -> Expect.Expectation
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


headerCount : String -> Main.Model -> Expect.Expectation
headerCount want =
    viewOf >> Query.find [ dataPart "count" ] >> Fixtures.countReads want


send : Main.Msg
send =
    Main.SendPressed "s1"


sendRequest : Int -> Api.Request
sendRequest n =
    Api.sendRequest "page-1" ("page-1:" ++ String.fromInt n) "s1"


{-| c1 and c2 answered as docket has them, c3 open.
-}
twoAnswered : Main.Model
twoAnswered =
    loadedWith Nothing [ answered "c1" "8080", answered "c2" "9090", open "c3" ]


{-| Two stacks, s1 and s2, each with one answered card.
-}
twoStacks : Main.Model
twoStacks =
    apply
        [ Main.BoardLoaded Nothing
            (Ok
                { seq = 1
                , home = ""
                , running = []
                , prefixes = []
                , units = []
                , notifications = Nothing
                , reports = []
                , schedulerOn = False
                , schedulerRuns = []
                , feed = []
                , undo = Nothing
                , sessions =
                    [ Fixtures.session [ answered "c1" "8080" ]
                    , { session = "s2", project = "/work/p", cards = [ answered "c4" "8080" ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }
                    ]
                }
            )
        ]
        Fixtures.fresh


sentCard : String -> Board.Card
sentCard cardId =
    let
        card : Board.Card
        card =
            answered cardId "8080"
    in
    { card | status = Sent }


laterCard : String -> Board.Card
laterCard cardId =
    let
        card : Board.Card
        card =
            open cardId
    in
    { card | status = Later }


withdrawnCard : String -> Board.Card
withdrawnCard cardId =
    let
        card : Board.Card
        card =
            open cardId
    in
    { card | status = Withdrawn }


firstChangeRow : { name : String, page : Main.Model, msg : Main.Msg, want : List Api.Request, line : Maybe String } -> Test
firstChangeRow row =
    test row.name <|
        \_ ->
            row.page
                |> Expect.all
                    [ \m -> Main.requestsFor m row.msg |> Expect.equal row.want
                    , apply [ row.msg ] >> cardShows "c1" "open" 0
                    , apply [ row.msg ] >> syncLine row.line
                    , apply [ row.msg ] >> requestsAlong (List.repeat 12 Main.RetryTicked) >> List.concat >> Expect.equal []
                    ]


changeRow : { name : String, msgs : List Main.Msg, want : Api.Request, state : String } -> Test
changeRow row =
    test row.name <|
        \_ ->
            start
                |> Expect.all
                    [ requestsAlong row.msgs >> List.concat >> Expect.equal [ row.want ]
                    , apply row.msgs >> cardShows "c1" row.state 1
                    , apply row.msgs >> .focused >> Expect.equal (Just "c2")
                    ]


retryRow : { n : Int, failure : Http.Response String, wait : Int } -> Test
retryRow row =
    test ("attempt " ++ String.fromInt row.n ++ " is followed by a wait of " ++ String.fromInt row.wait ++ " s") <|
        \_ ->
            apply [ pick "c1" ] start
                |> failedAttempts row.n (Api.changeResult row.failure)
                |> ticksToSend
                |> Expect.equal ( row.wait, [ answer 1 "c1" "8080" ] )


thirdFailure : List Main.Msg
thirdFailure =
    [ pick "c1", failed 1, Main.RetryTicked, failed 1, Main.RetryTicked, Main.RetryTicked, failed 1 ]


open : String -> Board.Card
open cardId =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = cardId }


answered : String -> String -> Board.Card
answered cardId value =
    let
        card : Board.Card
        card =
            open cardId
    in
    { card | status = Answered, answer = value }


boardOf : Int -> Maybe String -> List Board.Card -> Board.Board
boardOf seq undo cards =
    { seq = seq, home = "", running = [], prefixes = [], units = [], notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = undo, sessions = [ Fixtures.session cards ] }


{-| The open c2, which follows the card of that id: the board serves its quote
with this answer.
-}
follower : String -> String -> Board.Card
follower followed value =
    let
        card : Board.Card
        card =
            open "c2"
    in
    { card | follows = Just { card = followed, question = "Which port?", answer = value } }


{-| c2 quotes the question and this answer; "" for the question alone.
-}
quoteReads : String -> Main.Model -> Expect.Expectation
quoteReads value =
    viewOf
        >> Query.find [ Selector.id "card-c2" ]
        >> Expect.all
            [ Query.find [ dataPart "follows-question" ] >> Query.has [ Selector.exactText "Which port?" ]
            , if value == "" then
                Query.findAll [ dataPart "follows-answer" ] >> Query.count (Expect.equal 0)

              else
                Query.find [ dataPart "follows-answer" ] >> Query.has [ Selector.exactText value ]
            ]


loadedWith : Maybe String -> List Board.Card -> Main.Model
loadedWith undo cards =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 undo cards)) ] Fixtures.fresh


start : Main.Model
start =
    loadedWith Nothing [ open "c1", open "c2", open "c3" ]


{-| s1 with c1, c2 and c3 open, and s2, whose tab can be closed.
-}
withClosable : Main.Model
withClosable =
    apply
        [ Main.BoardLoaded Nothing
            (Ok
                { seq = 1
                , home = ""
                , running = []
                , prefixes = []
                , units = []
                , notifications = Nothing
                , reports = []
                , schedulerOn = False
                , schedulerRuns = []
                , feed = []
                , undo = Nothing
                , sessions = [ Fixtures.session [ open "c1", open "c2", open "c3" ], Fixtures.closable "s2" [] ]
                }
            )
        ]
        Fixtures.fresh


close : Main.Msg
close =
    Main.ClosePressed "s2"


{-| c3 was picked in another tab, and is the card the board would undo.
-}
elsewhere : Main.Model
elsewhere =
    loadedWith (Just "c3") [ open "c1", open "c2", answered "c3" "9090" ]


{-| A page that restored a report of another page, saved while its pick on c1
waited to be sent again.
-}
restored : Main.Model
restored =
    savedModel [ pick "c1", Main.ChangeReplied "page-0:1" Sync.Failed ] start


{-| A page that restored the model another page saved after these messages.
-}
savedModel : List Main.Msg -> Main.Model -> Main.Model
savedModel msgs base =
    restoring { messages = [], scroll = { x = 0, y = 0 }, model = Just (apply msgs { base | page = "page-0" }) }


{-| A page that restored a report without a model: a board with this undo card,
then these messages.
-}
replayed : Maybe String -> List Main.Msg -> Main.Model
replayed undo msgs =
    let
        loaded : Main.Msg
        loaded =
            Main.BoardLoaded Nothing (Ok (boardOf 1 undo [ open "c1", open "c2", answered "c3" "9090" ]))
    in
    restoring { messages = loaded :: msgs, scroll = { x = 0, y = 0 }, model = Nothing }


restoring : Main.Report -> Main.Model
restoring report =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok report) ]


notify : Main.Msg
notify =
    Main.PushTurnedOn { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }


pick : String -> Main.Msg
pick cardId =
    Main.AnswerPressed cardId "8080"


landed : Int -> Int -> Main.Msg
landed n seq =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) (Sync.Landed seq)


failed : Int -> Main.Msg
failed n =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) Sync.Failed


refused : Int -> String -> Main.Msg
refused n why =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n)
        (Api.changeResult (status 409 (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))))


status : Int -> String -> Http.Response String
status code body =
    Http.BadStatus_ { url = "", statusCode = code, statusText = "", headers = Dict.empty } body


changes : Int -> List Board.Card -> Main.Msg
changes seq cards =
    Main.BoardChanged Nothing (boardOf seq Nothing cards)


whole : Int -> List Board.Card -> Main.Msg
whole seq cards =
    Main.BoardLoaded Nothing (Ok (boardOf seq Nothing cards))


answer : Int -> String -> String -> Api.Request
answer n card value =
    Api.answerRequest "page-1" ("page-1:" ++ String.fromInt n) card value


{-| The board request of a page whose board is at seq 1.
-}
nextBoard : Api.Request
nextBoard =
    Api.boardRequest "page-1" 1 Nothing


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


{-| The requests each message sets off, in turn.
-}
requestsAlong : List Main.Msg -> Main.Model -> List (List Api.Request)
requestsAlong msgs model =
    List.foldl (\msg ( m, soFar ) -> ( apply [ msg ] m, Main.requestsFor m msg :: soFar )) ( model, [] ) msgs
        |> Tuple.second
        |> List.reverse


{-| How many ticks it takes until one sends something, and what it sends; gives
up after 20.
-}
ticksToSend : Main.Model -> ( Int, List Api.Request )
ticksToSend model =
    tickFrom 1 model


tickFrom : Int -> Main.Model -> ( Int, List Api.Request )
tickFrom n model =
    let
        requests : List Api.Request
        requests =
            Main.requestsFor model Main.RetryTicked
    in
    if List.isEmpty requests && n < 20 then
        tickFrom (n + 1) (apply [ Main.RetryTicked ] model)

    else
        ( n, requests )


{-| The page after its wait ended and the change was sent again.
-}
untilSent : Main.Model -> Main.Model
untilSent model =
    apply (List.repeat (Tuple.first (ticksToSend model)) Main.RetryTicked) model


{-| The page after the first change's attempts 1 to n failed this way.
-}
failedAttempts : Int -> Sync.Reply -> Main.Model -> Main.Model
failedAttempts n reply model =
    let
        after : Main.Model
        after =
            apply [ Main.ChangeReplied "page-1:1" reply ] model
    in
    if n <= 1 then
        after

    else
        failedAttempts (n - 1) reply (untilSent after)


viewOf : Main.Model -> Query.Single Main.Msg
viewOf model =
    Main.view model |> Query.fromHtml


cardShows : String -> String -> Int -> Main.Model -> Expect.Expectation
cardShows cardId state unsent =
    viewOf
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Expect.all
            [ Query.has [ dataState state ]
            , Query.findAll [ dataPart "unsent", Selector.exactText "Not sent yet" ] >> Query.count (Expect.equal unsent)
            , Query.findAll [ dataPart "unsent" ] >> Query.count (Expect.equal unsent)
            ]


pickedOption : String -> String -> Main.Model -> Expect.Expectation
pickedOption cardId label =
    viewOf
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Query.find [ Selector.class "option-picked" ]
        >> Query.has [ Selector.text label ]


syncLine : Maybe String -> Main.Model -> Expect.Expectation
syncLine want model =
    case want of
        Just line ->
            viewOf model
                |> Query.find [ dataPiece "sync" ]
                |> Query.children []
                |> Query.index 0
                |> Query.has [ Selector.text line ]

        Nothing ->
            viewOf model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)


dataState : String -> Selector
dataState name =
    Selector.attribute (Html.Attributes.attribute "data-state" name)


messageSuite : Test
messageSuite =
    describe "messages to a session, and the dismissing of them"
        [ describe "are changes, sent now when nothing is ahead"
            (List.map
                (\( title, add, want ) ->
                    test title <|
                        \_ ->
                            ( add Sync.empty |> Tuple.second |> Maybe.map sentAs
                            , add (queued [ "ahead" ]) |> Tuple.second |> Maybe.map sentAs
                            )
                                |> Expect.equal ( Just ( "page-1:1", want ), Nothing )
                )
                [ ( "a message", Sync.sendMessage "page-1" (toS1 "one"), Sync.Message (toS1 "one") )
                , ( "a Dismiss", Sync.dismissMessages "page-1" "s1", Sync.Dismiss { session = "s1" } )
                ]
            )
        , describe "go to docket as their own requests"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            let
                                base : Main.Model
                                base =
                                    Fixtures.fresh
                            in
                            Main.requestsFor { base | sync = replied 1 Sync.Failed emptyBoard queue } Main.RetryTicked
                                |> Expect.equal [ want ]
                )
                [ ( "a message posts its text", queued [ "one" ], Api.messageRequest "page-1" "page-1:1" "s1" "one" )
                , ( "a Dismiss is a remove that names no card", dismissed Sync.empty, Api.removeRequest "page-1" "page-1:1" "s1" [] )
                ]
            )
        , describe "are written to storage and sent by a page that reads them back"
            (List.map
                (\( title, add, kind ) ->
                    test title <|
                        \_ ->
                            let
                                ( queue, made ) =
                                    add Sync.empty

                                written : List Encode.Value
                                written =
                                    Sync.writes Sync.empty queue
                                        |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
                            in
                            ( List.map (Decode.decodeValue (Decode.at [ "action", "type" ] Decode.string)) written
                            , Sync.toSend (Sync.fromStorage (Encode.encode 0 (Encode.list identity written)))
                            )
                                |> Expect.equal ( [ Ok kind ], made )
                )
                [ ( "a message", Sync.sendMessage "page-1" (toS1 "one\ntwo"), "message" )
                , ( "a Dismiss", Sync.dismissMessages "page-1" "s1", "dismiss" )
                ]
            )
        , test "a Dismiss stored with the batches it named is still sent" <|
            \_ ->
                Sync.fromStorage
                    (Encode.encode 0
                        (Encode.list identity
                            [ storedChange 1
                                ""
                                [ ( "type", Encode.string "dismiss" ), ( "session", Encode.string "s1" ), ( "batches", Encode.list Encode.string [ "b1" ] ) ]
                                { status = Open, answer = "" }
                            ]
                        )
                    )
                    |> Sync.toSend
                    |> Maybe.map sentAs
                    |> Expect.equal (Just ( "page-1:1", Sync.Dismiss { session = "s1" } ))
        , describe "the encoded queue decodes to the one saved"
            (List.map
                (\( title, saved ) ->
                    test title <|
                        \_ ->
                            Sync.encode saved
                                |> Maybe.map (Decode.decodeValue Sync.decoder)
                                |> Expect.equal (Just (Ok saved))
                )
                [ ( "with a pending message and Dismiss", queued [ "one" ] |> dismissed )
                , ( "with a landed message", queued [ "one" ] |> replied 1 (Sync.Landed 2) goneBoard )
                , ( "with a refused message", queued [ "one" ] |> replied 1 (Sync.Refused "unknown session s1") goneBoard )
                , ( "with a refused Dismiss", dismissed Sync.empty |> replied 1 (Sync.Refused "disk full") goneBoard )
                , ( "with a refused message's place behind a held and a landed one"
                  , queued [ "landed", "refused" ]
                        |> replied 1 (Sync.Landed 2) goneBoard
                        |> replied 2 (Sync.Refused "too long") goneBoard
                  )
                , ( "with a pending remove pressed on Work", removeQueued True )
                , ( "with a refused remove pressed on Work", removeQueued True |> replied 1 (Sync.Refused "disk full") goneBoard )
                ]
            )
        , describe "a removal says where its remove was pressed"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            Sync.removals goneBoard queue
                                |> Expect.equal [ want ]
                )
                [ ( "pending, pressed on Work", removeQueued True, removalOfS1 True Nothing True )
                , ( "pending, pressed on a stack", removeQueued False, removalOfS1 True Nothing False )
                , ( "refused, pressed on Work"
                  , removeQueued True |> replied 1 (Sync.Refused "disk full") goneBoard
                  , removalOfS1 False (Just "disk full") True
                  )
                , ( "refused, pressed on a stack"
                  , removeQueued False |> replied 1 (Sync.Refused "disk full") goneBoard
                  , removalOfS1 False (Just "disk full") False
                  )
                ]
            )
        , test "a refused remove pressed on a stack goes once the session, gone on under a new id, has a later board with a card under its former id" <|
            \_ ->
                let
                    held : Board.Session
                    held =
                        Fixtures.session [ Fixtures.card ]

                    base : Board.Running
                    base =
                        Fixtures.running "s2"

                    later : Board.Board
                    later =
                        messageBoard 2 [ { base | formerly = [ "s1" ] } ] [ { held | session = "s1" } ]
                in
                removeQueued False
                    |> replied 1 (Sync.Refused "unknown session s1") goneBoard
                    |> Sync.boardShown later
                    |> Sync.removals later
                    |> Expect.equal []
        , test "a queued remove and a refused one saved without where they were pressed read as pressed on a stack" <|
            \_ ->
                """{"made":1,"pending":[{"id":"page-1:1","card":"","action":{"type":"remove","session":"s1","name":"Fix fonts","project":"shop","cards":[]},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"removeRefusals":{"s2":{"name":"x","project":"p","why":"no","seq":1}}}"""
                    |> Decode.decodeString Sync.decoder
                    |> Result.map (Sync.removals goneBoard)
                    |> Expect.equal
                        (Ok
                            [ removalOfS1 True Nothing False
                            , { session = "s2", name = "x", project = "p", unsent = False, refused = Just "no", onWork = False }
                            ]
                        )
        , test "a queue saved before messages still decodes, with none" <|
            \_ ->
                """{"made":1,"pending":[],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"removeRefusals":{"s2":{"name":"x","project":"p","why":"no","seq":1}}}"""
                    |> Decode.decodeString Sync.decoder
                    |> Result.map (Sync.messages emptyBoard)
                    |> Expect.equal (Ok [])
        , describe "a message docket holds reads by what the board says of its session"
            (List.map
                (\( title, ( running, replacedBy ), state ) ->
                    test title <|
                        \_ ->
                            let
                                held : Board.Session
                                held =
                                    sessionHolding "s1" [ ( "b1", "one" ) ]
                            in
                            Sync.messages (messageBoard 1 running [ { held | replacedBy = replacedBy } ]) Sync.empty
                                |> Expect.equal [ onBoard "s1" "one" state ]
                )
                [ ( "not picked up yet while its running line takes messages", ( [ takingAs "s1" ], Nothing ), Sync.NotPickedUp )
                , ( "ended when its running line takes none", ( [ Fixtures.running "s1" ], Nothing ), Sync.EndedBefore Nothing )
                , ( "ended when no running session has its id", ( [], Nothing ), Sync.EndedBefore Nothing )
                , ( "ended when its id is only a running session's former one", ( [ formerlyS1 ], Nothing ), Sync.EndedBefore Nothing )
                , ( "replaced when it has a successor", ( [], Just "s3" ), Sync.ReplacedBefore Nothing )
                ]
            )
        , test "a message not taken yet is unsent, under the name and project it was sent with" <|
            \_ ->
                Sync.messages emptyBoard (queued [ "one" ])
                    |> Expect.equal [ mine "one" Sync.MessageUnsent ]
        , test "messages stand in the order sent: a refused one before one sent after it that docket took" <|
            \_ ->
                let
                    board : Board.Board
                    board =
                        messageBoard 1 [ takingAs "s1" ] [ sessionHolding "s1" [ ( "b0", "zero" ) ] ]
                in
                queued [ "refused", "landed", "pending" ]
                    |> replied 1 (Sync.Refused "too long") board
                    |> replied 2 (Sync.Landed 5) board
                    |> Sync.messages board
                    |> Expect.equal
                        [ onBoard "s1" "zero" Sync.NotPickedUp
                        , mine "refused" (Sync.MessageRefused "page-1:1" "too long")
                        , mine "landed" Sync.NotPickedUp
                        , mine "pending" Sync.MessageUnsent
                        ]
        , describe "the board's messages stand by the number of their batch, whichever session holds them"
            (List.map
                (\( title, ( former, current ), want ) ->
                    test title <|
                        \_ ->
                            Sync.messages
                                (messageBoard 1 [ formerlyS1 ] [ sessionHolding "new" [ ( current, "second" ) ], sessionHolding "s1" [ ( former, "first" ) ] ])
                                Sync.empty
                                |> Expect.equal want
                )
                [ ( "one held under a former id before a later one under the new id"
                  , ( "b1", "b2" )
                  , [ onBoard "s1" "first" (Sync.EndedBefore Nothing), onBoard "new" "second" Sync.NotPickedUp ]
                  )
                , ( "b2 before b10"
                  , ( "b2", "b10" )
                  , [ onBoard "s1" "first" (Sync.EndedBefore Nothing), onBoard "new" "second" Sync.NotPickedUp ]
                  )
                ]
            )
        , test "a refused message keeps its place once the board shows the one sent after it" <|
            \_ ->
                let
                    before : Board.Board
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Board.Board
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "later", "page-1:2" ) ] ]
                in
                queued [ "refused", "later" ]
                    |> replied 1 (Sync.Refused "too long") before
                    |> replied 2 (Sync.Landed 2) before
                    |> Sync.boardShown after
                    |> Sync.messages after
                    |> Expect.equal
                        [ mine "refused" (Sync.MessageRefused "page-1:1" "too long")
                        , onBoard "s1" "later" Sync.NotPickedUp
                        ]
        , test "a refused message stands behind one that had landed unshown when it was refused, also once the board shows that one" <|
            \_ ->
                let
                    before : Board.Board
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Board.Board
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "landed", "page-1:1" ) ] ]

                    queue : Sync.Queue
                    queue =
                        queued [ "landed", "refused" ]
                            |> replied 1 (Sync.Landed 2) before
                            |> replied 2 (Sync.Refused "too long") before
                in
                ( Sync.messages before queue, Sync.messages after (Sync.boardShown after queue) )
                    |> Expect.equal
                        ( [ mine "landed" Sync.NotPickedUp, mine "refused" (Sync.MessageRefused "page-1:2" "too long") ]
                        , [ onBoard "s1" "landed" Sync.NotPickedUp, mine "refused" (Sync.MessageRefused "page-1:2" "too long") ]
                        )
        , test "a refused message saved with no place stands before every message of the board" <|
            \_ ->
                """{"made":1,"pending":[],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"refusedMessages":[{"change":{"id":"page-1:1","card":"","action":{"type":"message","session":"s1","name":"Fix fonts","project":"shop","text":"refused"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},"why":"too long"}]}"""
                    |> Decode.decodeString Sync.decoder
                    |> Result.map (Sync.boardShown goneBoard >> Sync.messages goneBoard)
                    |> Expect.equal
                        (Ok
                            [ mine "refused" (Sync.MessageRefused "page-1:1" "too long")
                            , onBoard "s1" "one" (Sync.EndedBefore Nothing)
                            , onBoard "s1" "two" (Sync.EndedBefore Nothing)
                            , otherMessage
                            ]
                        )
        , describe "a message the board holds under its change id, its reply not yet seen by the board, shows once and goes when claimed"
            (List.map
                (\( title, outcome ) ->
                    test title <|
                        \_ ->
                            let
                                holding : Board.Board
                                holding =
                                    messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "one", "page-1:1" ) ] ]

                                claimed : Board.Board
                                claimed =
                                    messageBoard 3 [ takingAs "s1" ] []

                                shown : Sync.Queue
                                shown =
                                    queued [ "one" ] |> replied 1 outcome emptyBoard |> Sync.boardShown holding
                            in
                            ( Sync.messages holding shown, Sync.messages claimed (Sync.boardShown claimed shown) )
                                |> Expect.equal ( [ onBoard "s1" "one" Sync.NotPickedUp ], [] )
                )
                [ ( "with the reply lost", Sync.Failed )
                , ( "with the message landed", Sync.Landed 9 )
                ]
            )
        , test "a landed message stands until the board shows it, and then once" <|
            \_ ->
                let
                    before : Board.Board
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Board.Board
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionHolding "s1" [ ( "b1", "one" ) ] ]

                    landedOne : Sync.Queue
                    landedOne =
                        queued [ "one" ] |> replied 1 (Sync.Landed 2) before
                in
                ( Sync.messages before landedOne, Sync.messages after (Sync.boardShown after landedOne) )
                    |> Expect.equal ( [ mine "one" Sync.NotPickedUp ], [ onBoard "s1" "one" Sync.NotPickedUp ] )
        , test "a stored message refused before the first board is shown, and not held for one" <|
            \_ ->
                let
                    refusedOne : Sync.Queue
                    refusedOne =
                        readBack [ "one" ]
                            |> replied 1 (Sync.Refused "too long") emptyBoard

                    ( placed, gone ) =
                        Sync.placeRefusals emptyBoard refusedOne
                in
                ( Sync.messages emptyBoard refusedOne, Sync.messages emptyBoard placed, gone )
                    |> Expect.equal
                        ( [ mine "one" (Sync.MessageRefused "page-1:1" "too long") ]
                        , [ mine "one" (Sync.MessageRefused "page-1:1" "too long") ]
                        , []
                        )
        , describe "a stored message refused before the first board takes its place from that board"
            (List.map
                (\( title, ( texts, replies, held ), want ) ->
                    test title <|
                        \_ ->
                            let
                                first : Board.Board
                                first =
                                    messageBoard 2 [] [ sessionSent "s1" held ]
                            in
                            readBack texts
                                |> replies
                                |> Sync.boardShown first
                                |> Sync.messages first
                                |> Expect.equal want
                )
                [ ( "behind one docket already held"
                  , ( [ "second" ]
                    , replied 1 (Sync.Refused "too long") emptyBoard
                    , [ ( "b1", "first", "" ) ]
                    )
                  , [ onBoard "s1" "first" (Sync.EndedBefore Nothing)
                    , mine "second" (Sync.MessageRefused "page-1:1" "too long")
                    ]
                  )
                , ( "ahead of a stored one sent after it that docket took before that board"
                  , ( [ "second", "third" ]
                    , replied 1 (Sync.Refused "too long") emptyBoard >> replied 2 (Sync.Landed 2) emptyBoard
                    , [ ( "b1", "first", "" ), ( "b2", "third", "page-1:2" ) ]
                    )
                  , [ onBoard "s1" "first" (Sync.EndedBefore Nothing)
                    , mine "second" (Sync.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (Sync.EndedBefore Nothing)
                    ]
                  )
                , ( "ahead of one sent after it that the board holds, its reply not yet in"
                  , ( [ "second", "third" ]
                    , replied 1 (Sync.Refused "too long") emptyBoard
                    , [ ( "b1", "first", "" ), ( "b2", "third", "page-1:2" ) ]
                    )
                  , [ onBoard "s1" "first" (Sync.EndedBefore Nothing)
                    , mine "second" (Sync.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (Sync.EndedBefore Nothing)
                    ]
                  )
                , ( "ahead of all when the board holds only one sent after it"
                  , ( [ "second", "third" ]
                    , replied 1 (Sync.Refused "too long") emptyBoard >> replied 2 (Sync.Landed 2) emptyBoard
                    , [ ( "b1", "third", "page-1:2" ) ]
                    )
                  , [ mine "second" (Sync.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (Sync.EndedBefore Nothing)
                    ]
                  )
                , ( "behind one docket took before the refusal, which does not count as sent after it"
                  , ( [ "zero", "second" ]
                    , replied 1 (Sync.Landed 2) emptyBoard >> replied 2 (Sync.Refused "too long") emptyBoard
                    , [ ( "b1", "zero", "page-1:1" ), ( "b2", "first", "" ) ]
                    )
                  , [ onBoard "s1" "zero" (Sync.EndedBefore Nothing)
                    , onBoard "s1" "first" (Sync.EndedBefore Nothing)
                    , mine "second" (Sync.MessageRefused "page-1:2" "too long")
                    ]
                  )
                ]
            )
        , test "a later board with a newer message leaves a refused message where the first board put it" <|
            \_ ->
                let
                    first : Board.Board
                    first =
                        messageBoard 2 [] [ sessionSent "s1" [ ( "b1", "first", "" ) ] ]

                    later : Board.Board
                    later =
                        messageBoard 3 [] [ sessionSent "s1" [ ( "b1", "first", "" ), ( "b5", "newer", "page-2:1" ) ] ]
                in
                readBack [ "second" ]
                    |> replied 1 (Sync.Refused "too long") emptyBoard
                    |> Sync.boardShown first
                    |> Sync.boardShown later
                    |> Sync.messages later
                    |> Expect.equal
                        [ onBoard "s1" "first" (Sync.EndedBefore Nothing)
                        , mine "second" (Sync.MessageRefused "page-1:1" "too long")
                        , onBoard "s1" "newer" (Sync.EndedBefore Nothing)
                        ]
        , test "a refused message saved before a board placed it is not moved by one shown after it is read back" <|
            \_ ->
                let
                    first : Board.Board
                    first =
                        messageBoard 2 [] [ sessionSent "s1" [ ( "b1", "first", "" ) ] ]
                in
                readBack [ "second" ]
                    |> replied 1 (Sync.Refused "too long") emptyBoard
                    |> Sync.encode
                    |> Maybe.map (Decode.decodeValue Sync.decoder >> Result.map (Sync.boardShown first >> Sync.messages first))
                    |> Expect.equal
                        (Just
                            (Ok
                                [ mine "second" (Sync.MessageRefused "page-1:1" "too long")
                                , onBoard "s1" "first" (Sync.EndedBefore Nothing)
                                ]
                            )
                        )
        , describe "a refused message stays until its own Dismiss"
            (List.map
                (\( title, after, want ) ->
                    test title <|
                        \_ ->
                            queued [ "one", "two" ]
                                |> replied 1 (Sync.Refused "no") emptyBoard
                                |> replied 2 (Sync.Refused "not now") emptyBoard
                                |> after
                                |> Sync.messages emptyBoard
                                |> Expect.equal want
                )
                [ ( "which takes that one only", Sync.dropRefusedMessage "page-1:1", [ mine "two" (Sync.MessageRefused "page-1:2" "not now") ] )
                , ( "over a board that does not hold its session", Sync.boardShown emptyBoard, [ mine "one" (Sync.MessageRefused "page-1:1" "no"), mine "two" (Sync.MessageRefused "page-1:2" "not now") ] )
                , ( "over a whole board from another log", Sync.forgetLog, [ mine "one" (Sync.MessageRefused "page-1:1" "no"), mine "two" (Sync.MessageRefused "page-1:2" "not now") ] )
                ]
            )
        , describe "a Dismiss, or a Remove, of the session"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            ( Sync.messages goneBoard queue, Sync.removals goneBoard queue )
                                |> Expect.equal ( want, [] )
                )
                [ ( "hides its messages while the Dismiss is pending, and no other session's", dismissed Sync.empty, [ otherMessage ] )
                , ( "hides them once the Dismiss has landed and the board does not show it", dismissed Sync.empty |> replied 1 (Sync.Landed 2) goneBoard, [ otherMessage ] )
                , ( "does not hide one sent after it", dismissed Sync.empty |> sendAlso "after", [ otherMessage, mine "after" Sync.MessageUnsent ] )
                , ( "does not hide one sent after it, both landed"
                  , dismissed Sync.empty
                        |> sendAlso "after"
                        |> replied 1 (Sync.Landed 2) goneBoard
                        |> replied 2 (Sync.Landed 3) goneBoard
                  , [ otherMessage, mine "after" (Sync.EndedBefore Nothing) ]
                  )
                , ( "hides a landed message taken before it"
                  , queued [ "one" ]
                        |> replied 1 (Sync.Landed 2) goneBoard
                        |> dismissed
                        |> replied 2 (Sync.Landed 3) goneBoard
                  , [ otherMessage ]
                  )
                , ( "brings them back with the reason when the Dismiss is refused"
                  , dismissed Sync.empty |> replied 1 (Sync.Refused "disk full") goneBoard
                  , [ onBoard "s1" "one" (Sync.EndedBefore (Just "disk full")), onBoard "s1" "two" (Sync.EndedBefore (Just "disk full")), otherMessage ]
                  )
                ]
            )
        , describe "a Remove of the session hides its messages too"
            (List.map
                (\( title, after ) ->
                    test title <|
                        \_ ->
                            Sync.removeStack "page-1" [] { session = "s1", name = "Fix fonts", project = "shop", cards = [], onWork = False } Sync.empty
                                |> Tuple.first
                                |> after
                                |> Sync.messages goneBoard
                                |> Expect.equal [ otherMessage ]
                )
                [ ( "while it is pending", identity )
                , ( "once it has landed and the board does not show it", replied 1 (Sync.Landed 2) goneBoard )
                ]
            )
        , describe "the reason a Dismiss was refused goes"
            (List.map
                (\( title, between ) ->
                    test title <|
                        \_ ->
                            let
                                later : Board.Board
                                later =
                                    messageBoard 9 [] [ sessionHolding "s1" [ ( "b4", "later" ) ] ]
                            in
                            dismissed Sync.empty
                                |> replied 1 (Sync.Refused "disk full") goneBoard
                                |> between
                                |> Sync.boardShown later
                                |> Sync.messages later
                                |> Expect.equal [ onBoard "s1" "later" (Sync.EndedBefore Nothing) ]
                )
                [ ( "on the next try", dismissed >> replied 2 (Sync.Landed 5) goneBoard )
                , ( "once the messages are gone", Sync.boardShown (messageBoard 2 [] []) )
                ]
            )
        , describe "undo passes over messages and Dismisses"
            (List.map
                (\( title, add ) ->
                    test title <|
                        \_ ->
                            let
                                undone : Sync.Queue -> Maybe (Maybe String)
                                undone =
                                    Sync.undo "page-1" Nothing (\_ -> { status = Answered, answer = "8080" }) >> Maybe.map Tuple.first

                                picked : Sync.Queue
                                picked =
                                    Sync.change "page-1" "c1" (Sync.Pick "8080") { status = Board.Open, answer = "" } Sync.empty
                                        |> Tuple.first
                            in
                            ( undone (add picked), undone (add Sync.empty) )
                                |> Expect.equal ( Just (Just "c1"), Nothing )
                )
                [ ( "a message made after a pick", sendAlso "one" )
                , ( "a Dismiss made after a pick", dismissed )
                ]
            )
        , describe "when its session goes on under a new id"
            (List.map
                (\( title, queue, ( sends, shows ) ) ->
                    test title <|
                        \_ ->
                            let
                                followed : Sync.Queue
                                followed =
                                    Sync.follow [ formerlyS1 ] queue
                            in
                            ( Sync.toSend followed |> Maybe.map sentAs, Sync.messages emptyBoard followed )
                                |> Expect.equal ( sends, shows )
                )
                [ ( "a pending message goes to it with its change id"
                  , queued [ "one" ]
                  , ( Just ( "page-1:1", Sync.Message (toNew "one") ), [ newMessage Sync.MessageUnsent ] )
                  )
                , ( "a refused message moves to it, and is not sent again"
                  , queued [ "one" ] |> replied 1 (Sync.Refused "no") emptyBoard
                  , ( Nothing, [ newMessage (Sync.MessageRefused "page-1:1" "no") ] )
                  )
                , ( "a landed message stays"
                  , queued [ "one" ] |> replied 1 (Sync.Landed 2) emptyBoard
                  , ( Nothing, [ mine "one" (Sync.EndedBefore Nothing) ] )
                  )
                , ( "a Dismiss stays"
                  , dismissed Sync.empty
                  , ( Just ( "page-1:1", Sync.Dismiss { session = "s1" } ), [] )
                  )
                ]
            )
        , test "a report's restored queue loses its pending message on the owner's next change, and keeps its refusals" <|
            \_ ->
                dismissed Sync.empty
                    |> sendAlso "refused"
                    |> sendAlso "pending"
                    |> replied 1 (Sync.Refused "disk full") goneBoard
                    |> replied 2 (Sync.Refused "too long") goneBoard
                    |> Sync.restored Sync.empty
                    |> Sync.discardRestored
                    |> Sync.messages goneBoard
                    |> Expect.equal
                        [ onBoard "s1" "one" (Sync.EndedBefore (Just "disk full"))
                        , onBoard "s1" "two" (Sync.EndedBefore (Just "disk full"))
                        , otherMessage
                        , mine "refused" (Sync.MessageRefused "page-1:2" "too long")
                        ]
        , test "a report's restored queue keeps why the switch was refused at the owner's next change" <|
            \_ ->
                Sync.switchScheduler "page-1" True Sync.empty
                    |> Tuple.first
                    |> replied 1 (Sync.Refused "no such name") emptyBoard
                    |> Sync.restored Sync.empty
                    |> Sync.discardRestored
                    |> Sync.switchRefusal
                    |> Expect.equal (Just "no such name")
        ]


{-| A queue holding a remove of s1, pressed on the Work tab or on a stack.
-}
removeQueued : Bool -> Sync.Queue
removeQueued onWork =
    Sync.removeStack "page-1" [] { session = "s1", name = "Fix fonts", project = "shop", cards = [], onWork = onWork } Sync.empty
        |> Tuple.first


removalOfS1 : Bool -> Maybe String -> Bool -> Sync.Removal
removalOfS1 unsent why onWork =
    { session = "s1", name = "Fix fonts", project = "shop", unsent = unsent, refused = why, onWork = onWork }


toS1 : String -> { session : String, name : String, project : String, text : String }
toS1 text =
    { session = "s1", name = "Fix fonts", project = "shop", text = text }


toNew : String -> { session : String, name : String, project : String, text : String }
toNew text =
    { session = "new", name = "Fix fonts", project = "shop", text = text }


{-| A message of this page to s1, as it shows.
-}
mine : String -> Sync.MessageState -> Sync.SessionMessage
mine text state =
    { session = "s1", name = "Fix fonts", project = "shop", text = text, state = state }


newMessage : Sync.MessageState -> Sync.SessionMessage
newMessage state =
    { session = "new", name = "Fix fonts", project = "shop", text = "one", state = state }


{-| A message the board holds, as it shows.
-}
onBoard : String -> String -> Sync.MessageState -> Sync.SessionMessage
onBoard session text state =
    { session = session, name = "", project = "", text = text, state = state }


otherMessage : Sync.SessionMessage
otherMessage =
    onBoard "s2" "other" (Sync.EndedBefore Nothing)


{-| These messages to s1, sent in turn from an empty queue.
-}
queued : List String -> Sync.Queue
queued texts =
    List.foldl sendAlso Sync.empty texts


{-| These messages to s1, sent in turn, as a reloaded page reads them back from
storage.
-}
readBack : List String -> Sync.Queue
readBack texts =
    Sync.writes Sync.empty (queued texts)
        |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
        |> Encode.list identity
        |> Encode.encode 0
        |> Sync.fromStorage


sendAlso : String -> Sync.Queue -> Sync.Queue
sendAlso text =
    Sync.sendMessage "page-1" (toS1 text) >> Tuple.first


dismissed : Sync.Queue -> Sync.Queue
dismissed =
    Sync.dismissMessages "page-1" "s1" >> Tuple.first


{-| The queue after this reply to the nth change.
-}
replied : Int -> Sync.Reply -> Board.Board -> Sync.Queue -> Sync.Queue
replied n outcome board queue =
    Sync.reply ("page-1:" ++ String.fromInt n) outcome board queue
        |> Maybe.map (\( after, _, _ ) -> after)
        |> Maybe.withDefault queue


sentAs : Sync.Change -> ( String, Sync.Action )
sentAs change =
    ( change.id, change.action )


messageBoard : Int -> List Board.Running -> List Board.Session -> Board.Board
messageBoard seq running sessions =
    { seq = seq, home = "", running = running, prefixes = [], units = [], notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, sessions = sessions }


emptyBoard : Board.Board
emptyBoard =
    messageBoard 1 [] []


{-| s1 and s2, neither running, with messages not picked up.
-}
goneBoard : Board.Board
goneBoard =
    messageBoard 1 [] [ sessionHolding "s1" [ ( "b1", "one" ), ( "b2", "two" ) ], sessionHolding "s2" [ ( "b3", "other" ) ] ]


sessionHolding : String -> List ( String, String ) -> Board.Session
sessionHolding id messages =
    sessionSent id (List.map (\( batch, text ) -> ( batch, text, "" )) messages)


{-| A session holding messages, each with the change id it was sent with.
-}
sessionSent : String -> List ( String, String, String ) -> Board.Session
sessionSent id messages =
    let
        held : Board.Session
        held =
            Fixtures.session []
    in
    { held | session = id, messages = List.map (\( batch, text, change ) -> { batch = batch, text = text, change = change }) messages }


takingAs : String -> Board.Running
takingAs id =
    let
        base : Board.Running
        base =
            Fixtures.running id
    in
    { base | takesMessages = True }


{-| The running session "new", which was s1.
-}
formerlyS1 : Board.Running
formerlyS1 =
    let
        base : Board.Running
        base =
            takingAs "new"
    in
    { base | formerly = [ "s1" ] }
