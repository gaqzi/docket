module Connection.ConnectionTest exposing (suite)

{-| What the page says when its snapshot polls fail: the sentence in the sync
line, the time of the last reply in it, the Reload button beside it, what a
report keeps of it, and the poll made when the page is brought back.
-}

import Browser.Events exposing (Visibility(..))
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import TestPage exposing (apply, flags, update, viewing)
import Threads.Threads as Threads
import Time


suite : Test
suite =
    describe "the board poll's connection sentence"
        [ describe "polls that count as failures"
            (List.map
                (\{ name, error, want } ->
                    test name <|
                        \_ ->
                            loaded
                                |> apply [ failedWith error, failedWith error ]
                                |> syncLine want
                )
                [ { name = "two network errors show the sentence", error = Http.NetworkError, want = Just since1534 }
                , { name = "two timeouts show the sentence", error = Http.Timeout, want = Just since1534 }
                , { name = "two 500s show the sentence", error = Http.BadStatus 500, want = Just since1534 }
                , { name = "two 503s show the sentence", error = Http.BadStatus 503, want = Just since1534 }
                , { name = "two 499s show nothing", error = Http.BadStatus 499, want = Nothing }
                , { name = "two 404s show nothing", error = Http.BadStatus 404, want = Nothing }
                , { name = "two unreadable bodies show nothing", error = Http.BadBody "no board", want = Nothing }
                , { name = "two bad URLs show nothing", error = Http.BadUrl "nowhere", want = Nothing }
                ]
            )
        , describe "how many polls in a row failed"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            loaded
                                |> apply msgs
                                |> syncLine want
                )
                [ { name = "one shows nothing", msgs = [ failed ], want = Nothing }
                , { name = "a third keeps the sentence", msgs = [ failed, failed, failed ], want = Just since1534 }
                , { name = "a success between two keeps them from being in a row", msgs = [ failed, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, failed ], want = Nothing }
                , { name = "a 404 between two does not count as a success", msgs = [ failed, failedWith (Http.BadStatus 404), failed ], want = Just since1534 }
                , { name = "an unreadable body between two does not count as a success", msgs = [ failed, failedWith (Http.BadBody "no board"), failed ], want = Just since1534 }
                , { name = "a bad URL between two does not count as a success", msgs = [ failed, failedWith (Http.BadUrl "nowhere"), failed ], want = Just since1534 }
                , { name = "a 404 after two does not remove the sentence", msgs = [ failed, failed, failedWith (Http.BadStatus 404) ], want = Just since1534 }
                , { name = "ticks between and after two do not move the time", msgs = [ Page.SnapshotReadsMsg SnapshotReads.Tick, failed, Page.SnapshotReadsMsg SnapshotReads.Tick, failed, Page.SnapshotReadsMsg SnapshotReads.Tick ], want = Just since1534 }
                ]
            )
        , describe "a success"
            (List.concatMap
                (\{ name, success } ->
                    [ test (name ++ " removes the sentence") <|
                        \_ ->
                            loaded
                                |> apply [ failed, failed, success ]
                                |> syncLine Nothing
                    , test (name ++ " starts the count again, so one failure after it shows nothing") <|
                        \_ ->
                            loaded
                                |> apply [ failed, failed, success, failed ]
                                |> syncLine Nothing
                    ]
                )
                [ { name = "a whole board", success = TestPage.boardLoaded (boardAt 2 [ Fixtures.card ]) }
                , { name = "the board the page already holds", success = TestPage.boardLoaded (boardAt 1 [ Fixtures.card ]) }
                , { name = "a changes reply", success = TestPage.boardChanged (boardAt 2 []) }
                , { name = "a stale changes reply", success = TestPage.boardChanged (boardAt 0 []) }
                , { name = "a 304", success = Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged }
                ]
            )
        , describe "which messages ask for the reply's time"
            (List.map
                (\{ name, msg, want } ->
                    test name <|
                        \_ ->
                            TestPage.asksReplyTime loaded msg
                                |> Expect.equal want
                )
                [ { name = "a whole board does", msg = TestPage.boardResponse (replied (replyBody True (boardAt 2 [ Fixtures.card ]))), want = True }
                , { name = "the board the page already holds does", msg = TestPage.boardResponse (replied (replyBody True (boardAt 1 [ Fixtures.card ]))), want = True }
                , { name = "a changes reply does", msg = TestPage.boardResponse (replied (replyBody False (boardAt 2 []))), want = True }
                , { name = "a stale changes reply does", msg = TestPage.boardResponse (replied (replyBody False (boardAt 0 []))), want = True }
                , { name = "a 304 does", msg = TestPage.boardResponse (refused 304), want = True }
                , { name = "a network error does not", msg = TestPage.boardResponse Http.NetworkError_, want = False }
                , { name = "a timeout does not", msg = TestPage.boardResponse Http.Timeout_, want = False }
                , { name = "a 500 does not", msg = TestPage.boardResponse (refused 500), want = False }
                , { name = "a 404 does not", msg = TestPage.boardResponse (refused 404), want = False }
                , { name = "a bad URL does not", msg = TestPage.boardResponse (Http.BadUrl_ "nowhere"), want = False }
                , { name = "an unreadable body does not", msg = TestPage.boardResponse (replied "no board"), want = False }
                , { name = "a tick does not", msg = Page.SnapshotReadsMsg SnapshotReads.Tick, want = False }
                , { name = "the reply's time itself does not", msg = Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at 15 35 0)), want = False }
                , { name = "the clock's offset does not", msg = Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), want = False }
                , { name = "a landed change's reply does not", msg = TestPage.replyLanded "page-1:1" 2, want = False }
                ]
            )
        , describe "which time is the last reply's"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            loaded
                                |> apply msgs
                                |> syncLine (Just ("No connection since " ++ want ++ ": the board may be out of date."))
                )
                [ { name = "when it was timed, not the tick before it", msgs = [ Page.SnapshotReadsMsg SnapshotReads.Tick, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix (Time.posixToMillis (at 15 35 0) + 400))), failed, failed ], want = "15:35" }
                , { name = "a later reply's replaces an earlier one's, and a tick after it does not", msgs = [ Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at 16 2 0)), Page.SnapshotReadsMsg SnapshotReads.Tick, failed, failed ], want = "16:02" }
                , { name = "the earlier one's while a later reply is not yet timed", msgs = [ Page.SnapshotReadsMsg SnapshotReads.Tick, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, failed, failed ], want = "15:34" }
                ]
            )
        , describe "the time of the last reply, in the page's local HH:MM"
            (List.map
                (\{ name, offset, replyAt, want } ->
                    test name <|
                        \_ ->
                            TestPage.fresh
                                |> apply [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead offset), Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed replyAt), failed, failed ]
                                |> syncLine (Just ("No connection since " ++ want ++ ": the board may be out of date."))
                )
                [ { name = "is UTC at offset 0", offset = 0, replyAt = at 15 34 0, want = "15:34" }
                , { name = "is ahead by a positive offset", offset = 60, replyAt = at 14 34 0, want = "15:34" }
                , { name = "is behind by a negative offset", offset = -300, replyAt = at 20 34 0, want = "15:34" }
                , { name = "takes an offset of half an hour", offset = 330, replyAt = at 10 4 0, want = "15:34" }
                , { name = "pads the hour and the minute with a zero", offset = 0, replyAt = at 9 5 0, want = "09:05" }
                , { name = "drops the seconds", offset = 0, replyAt = at 15 34 59, want = "15:34" }
                , { name = "wraps past midnight ahead", offset = 60, replyAt = at 23 30 0, want = "00:30" }
                , { name = "wraps past midnight behind", offset = -60, replyAt = at 0 30 0, want = "23:30" }
                ]
            )
        , describe "when no poll has had a reply since the page loaded"
            (List.map
                (\{ name, msgs, want } ->
                    test name <|
                        \_ ->
                            TestPage.fresh
                                |> apply msgs
                                |> syncLine want
                )
                [ { name = "one failure shows nothing", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), failed ], want = Nothing }
                , { name = "two failures name no time", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), failed, Page.SnapshotReadsMsg SnapshotReads.Tick, failed ], want = Just neverReplied }
                , { name = "a success never timed names no time, whatever the ticks", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), Page.SnapshotReadsMsg SnapshotReads.Tick, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, Page.SnapshotReadsMsg SnapshotReads.Tick, failed, failed ], want = Just neverReplied }
                , { name = "a 404 is no reply", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), failedWith (Http.BadStatus 404), failed, failed ], want = Just neverReplied }
                , { name = "the first success removes the sentence", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), failed, failed, Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged ], want = Nothing }
                ]
            )
        , describe "with changes queued"
            (List.map
                (\{ name, start, msgs, want } ->
                    test name <|
                        \_ ->
                            start
                                |> apply msgs
                                |> want
                )
                [ { name = "one failed poll leaves only the queue's text, with no Reload button", start = loaded, msgs = [ pick, failed ], want = plainLine "Sending 1 change…" }
                , { name = "the sentence follows the text of a change being sent", start = loaded, msgs = [ pick, failed, failed ], want = reloadLine ("Sending 1 change… " ++ since1534) }
                , { name = "the sentence follows the text of a change waiting to be sent", start = loaded, msgs = [ pick, changeFailed, failed, failed ], want = reloadLine ("No connection: 1 change waits to send. Retrying in 1 s. " ++ since1534) }
                , { name = "a change waiting to be sent has a Reload button while every poll gets through", start = loaded, msgs = waitingFourSeconds, want = reloadLine "No connection: 1 change waits to send. Retrying in 4 s." }
                , { name = "the Reload button stays in its place as the wait counts down", start = loaded, msgs = waitingFourSeconds ++ [ Page.RetryTicked ], want = reloadLine "No connection: 1 change waits to send. Retrying in 3 s." }
                , { name = "the sentence with no time follows it too", start = storedPick, msgs = [ failed, failed ], want = reloadLine ("Sending 1 change… " ++ neverReplied) }
                , { name = "the sentence stays when the change has landed", start = loaded, msgs = [ pick, failed, failed, TestPage.replyLanded "page-1:1" 2 ], want = reloadLine since1534 }
                ]
            )
        , test "pressing Reload on the line asks for the reload" <|
            \_ ->
                loaded
                    |> apply [ failed, failed ]
                    |> viewing
                    |> Query.find [ syncPiece ]
                    |> Query.find [ Selector.tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Page.ReloadPressed
        , test "pressing the rest of the line does nothing" <|
            \_ ->
                loaded
                    |> apply [ failed, failed ]
                    |> viewing
                    |> Query.find [ syncPiece ]
                    |> Event.simulate Event.click
                    |> Event.toResult
                    |> Expect.err
        , test "after 39 failed polls, one more sets off no command, so no reload" <|
            \_ ->
                loaded
                    |> apply (List.repeat 39 failed)
                    |> Main.update failed
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "the line keeps its Reload button while the newer-version bar shows its own" <|
            \_ ->
                loaded
                    |> apply [ Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged), failed, failed ]
                    |> Expect.all
                        [ reloadLine since1534
                        , viewing
                            >> Query.find [ Selector.attribute (Html.Attributes.attribute "data-piece" "reload") ]
                            >> Query.find [ Selector.tag "button" ]
                            >> Query.has [ Selector.exactText "Reload" ]
                        ]
        , test "a page restoring a report that showed the sentence shows its Reload button too" <|
            \_ ->
                restoring
                    |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just (apply [ failed, failed ] loaded) }) ]
                    |> reloadLine since1534
        , test "coming back to the page asks for the board alone, a change waiting to be sent or not" <|
            \_ ->
                Main.requestsFor (apply [ pick, changeFailed ] loaded) (Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Visible))
                    |> Expect.equal [ Requests.boardRequest "page-1" 1 Nothing ]
        , test "leaving the page asks for nothing" <|
            \_ ->
                Main.requestsFor loaded (Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Hidden))
                    |> Expect.equal []
        , test "a page restoring a report asks for nothing on coming back" <|
            \_ ->
                Main.requestsFor restoring (Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Visible))
                    |> Expect.equal []
        , describe "a change of visibility leaves the page as it was, its history included"
            (List.map
                (\{ name, visibility } ->
                    test name <|
                        \_ ->
                            loaded
                                |> update (Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged visibility))
                                |> Expect.equal loaded
                )
                [ { name = "coming back", visibility = Visible }
                , { name = "leaving", visibility = Hidden }
                ]
            )
        , test "the board shown stays as it was while polls fail" <|
            \_ ->
                loaded
                    |> apply [ failed, failed ]
                    |> Expect.all
                        [ .board >> Expect.equal (boardAt 1 [ Fixtures.card ])
                        , viewing >> Query.has [ Selector.id "card-c1" ]
                        ]
        , test "polling goes on while the sentence shows, and a failure asks for nothing itself" <|
            \_ ->
                loaded
                    |> apply [ failed, failed ]
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 1 Nothing ]
                        , \m -> Main.requestsFor m failed |> Expect.equal []
                        ]
        , describe "a report keeps the state"
            (List.map
                (\{ name, saved, after, want } ->
                    test name <|
                        \_ ->
                            saved
                                |> Page.encodeModel
                                |> Decode.decodeValue Page.modelDecoder
                                |> Result.map (apply after >> syncLine want)
                                |> Result.withDefault (Expect.fail "the saved model does not decode")
                )
                [ { name = "a model showing the sentence shows it again", saved = apply [ failed, failed ] loaded, after = [], want = Just since1534 }
                , { name = "a model that never had a reply shows the sentence with no time", saved = apply [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), failed, failed ] TestPage.fresh, after = [], want = Just neverReplied }
                , { name = "a model with one failed poll counts it", saved = apply [ failed ] loaded, after = [ failed ], want = Just since1534 }
                ]
            )
        , test "a model saved before the page counted failed polls decodes and shows no sentence" <|
            \_ ->
                Decode.decodeString Page.modelDecoder savedBefore
                    |> Result.map (syncLine Nothing)
                    |> Result.withDefault (Expect.fail "the saved model does not decode")
        ]


savedBefore : String
savedBefore =
    Encode.encode 0
        (Encode.object
            [ ( "page", Encode.string "page-1" )
            , ( "board", Snapshot.encode Fixtures.board )
            , ( "typed", Encode.object [] )
            , ( "open", Encode.list identity [] )
            , ( "optionDetails", Encode.object [] )
            , ( "focused", Encode.null )
            , ( "typing", Encode.null )
            ]
        )


{-| A time on one day, in UTC.
-}
at : Int -> Int -> Int -> Time.Posix
at hour minute second =
    Time.millisToPosix ((20000 * 86400 + hour * 3600 + minute * 60 + second) * 1000)


boardAt : Int -> List Snapshot.Card -> Snapshot.Snapshot
boardAt seq cards =
    { emptyBoard | seq = seq, sessions = [ Fixtures.session cards ] }


replied : String -> Http.Response String
replied body =
    Http.GoodStatus_ (metadata 200) body


refused : Int -> Http.Response String
refused status =
    Http.BadStatus_ (metadata status) ""


metadata : Int -> Http.Metadata
metadata status =
    { url = "/api/snapshot", statusCode = status, statusText = "", headers = Dict.empty }


{-| A snapshot reply's body, marked as the whole snapshot or as changes to it.
-}
replyBody : Bool -> Snapshot.Snapshot -> String
replyBody whole board =
    Snapshot.encode board
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.withDefault []
        |> (::) ( "whole", Encode.bool whole )
        |> Encode.object
        |> Encode.encode 0


{-| A page at offset 0 whose last reply, a snapshot holding c1, came at 15:34.
-}
loaded : Page.Model
loaded =
    TestPage.fresh
        |> apply
            [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0)
            , TestPage.boardLoaded (boardAt 1 [ Fixtures.card ])
            , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at 15 34 0))
            ]


{-| A page restoring a report that it has not loaded yet.
-}
restoring : Page.Model
restoring =
    Main.init { flags | report = Just "r1" }
        |> Tuple.first


{-| A pick whose third try has failed, so that it waits 4 s to be sent again.
-}
waitingFourSeconds : List Page.Msg
waitingFourSeconds =
    [ pick, changeFailed, Page.RetryTicked, changeFailed, Page.RetryTicked, Page.RetryTicked, changeFailed ]


changeFailed : Page.Msg
changeFailed =
    TestPage.replyFailed "page-1:1"


{-| A page that loaded with a pick in storage and has had no reply yet.
-}
storedPick : Page.Model
storedPick =
    Main.init { flags | unsent = Just """[{"id":"page-0:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}]""" }
        |> Tuple.first


since1534 : String
since1534 =
    "No connection since 15:34: the board may be out of date."


neverReplied : String
neverReplied =
    "No connection: the board may be out of date."


failedWith : Http.Error -> Page.Msg
failedWith error =
    TestPage.boardLoadedWith Nothing (Err error)


failed : Page.Msg
failed =
    failedWith Http.NetworkError


pick : Page.Msg
pick =
    Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080")


syncLine : Maybe String -> Page.Model -> Expect.Expectation
syncLine want model =
    case want of
        Just line ->
            reloadLine line model

        Nothing ->
            viewing model
                |> Query.findAll [ syncPiece ]
                |> Query.count (Expect.equal 0)


{-| The line reads the sentences, then on a row of its own the Reload button and
what a press of it loses.
-}
reloadLine : String -> Page.Model -> Expect.Expectation
reloadLine sentences =
    viewing
        >> Query.find [ syncPiece ]
        >> Query.children []
        >> Expect.all
            [ Query.count (Expect.equal 4)
            , Query.index 0 >> Query.has [ Selector.exactText (sentences ++ " ") ]
            , Query.index 1 >> Query.has [ Selector.tag "br" ]
            , Query.index 2 >> Query.has [ Selector.tag "button", Selector.exactText "Reload" ]
            , Query.index 3 >> Query.has [ Selector.exactText " (text you have typed but not sent is lost)" ]
            ]


{-| The line reads the sentences and holds nothing else.
-}
plainLine : String -> Page.Model -> Expect.Expectation
plainLine sentences =
    viewing
        >> Query.find [ syncPiece ]
        >> Query.children []
        >> Expect.all
            [ Query.count (Expect.equal 1)
            , Query.index 0 >> Query.has [ Selector.exactText sentences ]
            ]


syncPiece : Selector
syncPiece =
    Selector.attribute (Html.Attributes.attribute "data-piece" "sync")
