module SyncTest exposing (suite)

{-| The queue of the owner's changes, driven through the page: what is sent and
when, what a card shows meanwhile, and the line at the top of the page.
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
        , test "the title counts the pick at once, the send button only what docket has" <|
            \_ ->
                apply [ pick "c1" ] start
                    |> Expect.all
                        [ Main.document >> .title >> Expect.equal "(2) docket"
                        , viewOf >> Query.find [ dataPiece "send" ] >> Query.has [ dataState "nothing answered" ]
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
        , describe "the line at the top of the page"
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
                        [ \m -> Main.requestsFor m (refused 1 "card c1 was withdrawn") |> Expect.equal [ answer 2 "c2" "8080", nextBoard ]
                        , apply [ refused 1 "card c1 was withdrawn" ] >> cardShows "c1" "open" 0
                        , apply [ refused 1 "card c1 was withdrawn" ]
                            >> viewOf
                            >> Query.find [ Selector.id "card-c1" ]
                            >> Query.find [ dataPart "refused" ]
                            >> Query.has [ Selector.exactText "Not applied: card c1 was withdrawn" ]
                        ]
        , describe "a refusal's mark on its card"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            apply ([ pick "c1", refused 1 "card c1 was withdrawn" ] ++ msgs) start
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
                            apply ([ Main.TypedChanged "c1" "keep it", Main.TypedUsed "c1" ] ++ typedSince ++ [ refused 1 "card c1 already sent" ]) start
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
                    apply [ pick "c1", Main.AnswerPressed "c1" "9090", refused 1 "card c1 was withdrawn", Main.UndoKeyed ] start
                        |> cardShows "c1" "open" 1
            , test "queued behind a pick that is refused is dropped with it" <|
                \_ ->
                    apply [ pick "c1", Main.UndoKeyed ] start
                        |> Expect.all
                            [ \m -> Main.requestsFor m (refused 1 "card c1 was withdrawn") |> Expect.equal [ nextBoard ]
                            , apply [ refused 1 "card c1 was withdrawn" ] >> syncLine Nothing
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
                  , saved = apply [ pick "c1", refused 1 "card c1 was withdrawn", pick "c2", landed 2 2, pick "c3", failed 3 ] start
                  }
                , { name = "with nothing pending but picks made"
                  , saved = apply [ pick "c1", landed 1 2, changes 2 [ answered "c1" "8080" ] ] start
                  }
                , { name = "restored from a report", saved = restored }
                ]
            )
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
            ]
        ]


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
        card =
            Fixtures.card
    in
    { card | id = cardId }


answered : String -> String -> Board.Card
answered cardId value =
    let
        card =
            open cardId
    in
    { card | status = Answered, answer = value }


boardOf : Int -> Maybe String -> List Board.Card -> Board.Board
boardOf seq undo cards =
    { seq = seq, prefixes = [], units = [], undo = undo, sessions = [ Fixtures.session cards ] }


loadedWith : Maybe String -> List Board.Card -> Main.Model
loadedWith undo cards =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 undo cards)) ] Fixtures.fresh


start : Main.Model
start =
    loadedWith Nothing [ open "c1", open "c2", open "c3" ]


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
        loaded =
            Main.BoardLoaded Nothing (Ok (boardOf 1 undo [ open "c1", open "c2", answered "c3" "9090" ]))
    in
    restoring { messages = loaded :: msgs, scroll = { x = 0, y = 0 }, model = Nothing }


restoring : Main.Report -> Main.Model
restoring report =
    Main.init { page = "page-1", report = Just "r1", view = "board" }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok report) ]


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
    case msgs of
        [] ->
            []

        msg :: rest ->
            Main.requestsFor model msg :: requestsAlong rest (apply [ msg ] model)


{-| How many ticks it takes until one sends something, and what it sends; gives
up after 20.
-}
ticksToSend : Main.Model -> ( Int, List Api.Request )
ticksToSend model =
    tickFrom 1 model


tickFrom : Int -> Main.Model -> ( Int, List Api.Request )
tickFrom n model =
    let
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
                |> Query.has [ Selector.exactText line ]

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
