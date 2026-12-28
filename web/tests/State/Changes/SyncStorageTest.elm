module State.Changes.SyncStorageTest exposing (suite)

import Connection.Requests as Requests
import Expect
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Page.TopBar as TopBar
import State.Changes.SavedChanges as SavedChanges
import State.Changes.SyncFixtures exposing (Controls(..), answered, cardShows, changes, close, controls, failed, landed, open, pick, pickedOption, refused, reloaded, requestsAlong, restored, send, sendRefusals, sendShows, sending, sentCard, start, stored, storedChange, storedPick, syncLine, twoAnswered, unsentText, whole, withClosable, withdrawnCard)
import State.Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart)
import Threads.Threads as Threads


suite : Test
suite =
    describe "SyncStorage"
        [ storageSuite ]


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
                , { name = "an Undo of a change that is out is added", page = apply [ pick "c1" ] start, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [ "add page-1:2" ] }
                , { name = "a change that landed is removed", page = apply [ pick "c1" ] start, msg = landed 1 2, want = [ "remove page-1:1" ] }
                , { name = "a refused change is removed", page = apply [ pick "c1" ] start, msg = refused 1 "thread c1 was withdrawn", want = [ "remove page-1:1" ] }
                , { name = "a failed attempt writes nothing", page = apply [ pick "c1" ] start, msg = failed 1, want = [] }
                , { name = "a resend writes nothing", page = apply [ pick "c1", failed 1 ] start, msg = Page.RetryTicked, want = [] }
                , { name = "Undo removes a queued change", page = apply [ pick "c1", pick "c2" ] start, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "Undo removes a change waiting to be sent again", page = apply [ pick "c1", failed 1 ] start, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [ "remove page-1:1" ] }
                , { name = "Undo passes over a newer Notify and removes the pick before it", page = apply [ pick "c1", pick "c2", notify ] start, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "Undo leaves a Notify that is the only change", page = apply [ notify, failed 1 ] start, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [] }
                , { name = "a refusal removes the Undo it drops too"
                  , page = apply [ pick "c1", Page.ThreadsMsg Threads.UndoKeyed ] start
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
                , { name = "Undo leaves a close that is the only change", page = apply [ close, failed 1 ] withClosable, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [] }
                , { name = "Undo passes over a newer close and removes the pick before it", page = apply [ pick "c1", pick "c2", close ] withClosable, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [ "remove page-1:2" ] }
                , { name = "a tick on a restored report writes nothing", page = restored, msg = Page.RetryTicked, want = [] }
                , { name = "Undo on a restored report removes none of its saved changes", page = restored, msg = Page.ThreadsMsg Threads.UndoKeyed, want = [] }
                , { name = "a pick on a restored report adds only itself", page = restored, msg = pick "c2", want = [ "add page-1:1" ] }
                ]
            )
        , test "restoring a report writes nothing" <|
            \_ ->
                SavedChanges.writes TestPage.fresh.sync restored.sync
                    |> Expect.equal []
        , test "a pick made before a reload is shown as not sent after it" <|
            \_ ->
                reloadAfter [ pick "c1", failed 1 ] start
                    |> apply [ whole 1 [ open "c1", open "c2" ], failed 1 ]
                    |> Expect.all
                        [ cardShows "c1" "answered, picked" 1
                        , pickedOption "c1" "8080 (suggested) ✓"
                        , \m -> Main.requestsFor m Page.RetryTicked |> Expect.equal [ resent 1 "c1" "8080" ]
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
                reloadAfter [ Page.ThreadsMsg (Threads.TypedChanged "c1" "keep it"), Page.ThreadsMsg (Threads.TypedUsed "c1"), Page.ThreadsMsg (Threads.LaterPressed "c2") ] start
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
                            Main.requestsFor (reloaded row.unsent) Page.Started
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
                        , [ resent 2 "c2" "8080", Requests.boardRequest "page-2" 1 Nothing ]
                        , [ Requests.answerRequest "page-2" "page-2:1" "c3" "8080", Requests.boardRequest "page-2" 1 Nothing ]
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
                        [ writesOf (Page.ThreadsMsg Threads.UndoKeyed) >> Expect.equal [ "remove page-1:2" ]
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c2" "open" 0
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> syncLine (Just "Sending 1 change…")
                        ]
        , test "Undo takes back a stored change that is out" <|
            \_ ->
                reloaded (stored [ storedPick 1 "c1" "8080" ])
                    |> apply [ whole 1 [ open "c1", open "c2" ] ]
                    |> Expect.all
                        [ apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> cardShows "c1" "open" 1
                        , requestsAlong [ Page.ThreadsMsg Threads.UndoKeyed, landed 1 2 ]
                            >> Expect.equal [ [], [ Requests.undoRequest "page-2" "page-2:1" "c1", Requests.boardRequest "page-2" 1 Nothing ] ]
                        ]
        , test "a page restoring a report ignores the stored changes, also when the report fails to load" <|
            \_ ->
                Main.init { flags | page = "page-2", report = Just "r1", unsent = stored [ storedPick 1 "c1" "8080" ] }
                    |> Tuple.first
                    |> Expect.all
                        [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ Requests.reportFetchRequest "page-2" "r1" ]
                        , syncLine Nothing
                        , apply [ Page.ReportLoaded (Err "no such report") ] >> (\m -> Main.requestsFor m Page.Started) >> Expect.equal [ firstBoard, firstBacklog ]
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
                                    , viewing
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
                        , TestPage.replyRefused "page-2:1" "thread c1 was withdrawn"
                        ]
                    |> .notice
                    |> Expect.equal Nothing
        ]


{-| The page reloaded after these messages, finding what their writes left.
-}
reloadAfter : List Page.Msg -> Page.Model -> Page.Model
reloadAfter msgs model =
    reloaded (stored (storageAfter msgs model []))


storageAfter : List Page.Msg -> Page.Model -> List Encode.Value -> List Encode.Value
storageAfter msgs model held =
    case msgs of
        [] ->
            held

        msg :: rest ->
            let
                next : Page.Model
                next =
                    apply [ msg ] model
            in
            storageAfter rest next (List.foldl TestPage.storageWrite held (SavedChanges.writes model.sync next.sync))


{-| The writes a message sets off, as "add <id>", "replace <id>" or
"remove <id>", sorted.
-}
writesOf : Page.Msg -> Page.Model -> List String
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
    SavedChanges.writes model.sync (apply [ msg ] model).sync
        |> List.map (\value -> Decode.decodeValue named value |> Result.withDefault (Encode.encode 0 value))
        |> List.sort


storedSend : Int -> List String -> Encode.Value
storedSend n cards =
    storedChange n
        ""
        [ ( "type", Encode.string "send" ), ( "session", Encode.string "s1" ), ( "cards", Encode.list Encode.string cards ) ]
        { status = Open, answer = "" }


{-| The reloaded page's send of page-1's nth change, a pick.
-}
resent : Int -> String -> String -> Requests.Request
resent n card value =
    Requests.answerRequest "page-2" ("page-1:" ++ String.fromInt n) card value


firstBoard : Requests.Request
firstBoard =
    Requests.boardRequest "page-2" 0 Nothing


firstBacklog : Requests.Request
firstBacklog =
    Requests.backlogRequest "page-2"


notify : Page.Msg
notify =
    Page.TopBarMsg (TopBar.PushTurnedOn { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" })
