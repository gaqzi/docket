module Feed.FeedTest exposing (suite)

{-| The Feed section: its count, what it shows of each unread entry, "Mark read"
and its way to docket, and the feed in the snapshot and in a report.
-}

import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText exposing (Block(..), Inline(..), LinkKind(..))
import Main
import Page.Modals as Modals
import Page.Page as Page
import Page.PageView as PageView
import State.Changes.SavedChanges as SavedChanges
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads
import Time


suite : Test
suite =
    describe "the Feed tab"
        [ tabCount
        , entries
        , times
        , names
        , noProject
        , texts
        , marking
        , sending
        , refusals
        , undoing
        , reports
        , boardJson
        ]



-- THE SECTION


tabCount : Test
tabCount =
    describe "the link to the Feed tab counts the unread entries"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply row.msgs TestPage.fresh
                            |> viewing
                            |> feedTabReads row.want
            )
            [ { name = "with no count before the first board", msgs = [], want = "Feed" }
            , { name = "with no count for a board with no entry", msgs = [ loaded [] ], want = "Feed" }
            , { name = "1 for one entry, on the threads", msgs = [ loaded [ first ] ], want = "Feed (1)" }
            , { name = "2 on the threads", msgs = [ loaded [ first, second ] ], want = "Feed (2)" }
            , { name = "2 on Work", msgs = [ loaded [ first, second ], Page.TabOpened "work" ], want = "Feed (2)" }
            , { name = "2 on the backlog", msgs = [ loaded [ first, second ], Page.TabOpened "backlog" ], want = "Feed (2)" }
            , { name = "2 on the feed, as looking marks nothing", msgs = [ loaded [ first, second ], toFeed ], want = "Feed (2)" }
            , { name = "2 back on the threads after a look at the feed", msgs = [ loaded [ first, second ], toFeed, Page.TabOpened "board" ], want = "Feed (2)" }
            , { name = "the count of a later changes reply", msgs = [ loaded [ first ], changed [ first, second ] ], want = "Feed (2)" }
            ]
        )


entries : Test
entries =
    describe "the unread entries"
        [ describe "stand in the order docket gives them, over all projects and sessions"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs TestPage.fresh
                                |> viewing
                                |> entriesRead row.want
                )
                [ { name = "oldest first, f9 before f10"
                  , msgs = [ loaded [ first, { second | session = "s2", project = "/w/blog", projectName = "blog" } ], toFeed ]
                  , want = [ "Landed the first", "Landed the second" ]
                  }
                , { name = "a changes reply takes away one and adds one at the end"
                  , msgs = [ loaded [ first, second ], toFeed, changed [ second, third ] ]
                  , want = [ "Landed the second", "Landed the third" ]
                  }
                ]
            )
        , test "a page opened at /feed shows them and no thread" <|
            \_ ->
                Main.init { flags | view = "feed" }
                    |> Tuple.first
                    |> apply [ loaded [ first ] ]
                    |> viewing
                    |> Expect.all
                        [ entriesRead [ "Landed the first" ]
                        , Query.hasNot [ dataPiece "lanes" ]
                        , Query.hasNot [ exactText "Nothing to read" ]
                        ]
        , test "with none the tab says \"Nothing to read\"" <|
            \_ ->
                apply [ loaded [], toFeed ] TestPage.fresh
                    |> viewing
                    |> Expect.all
                        [ Query.find [ dataPiece "feed" ] >> Query.has [ exactText "Nothing to read" ]
                        , Query.findAll [ dataPiece "feed-entry" ] >> Query.count (Expect.equal 0)
                        ]
        , test "opening the tab asks docket for nothing" <|
            \_ ->
                Main.requestsFor (apply [ loaded [ first ] ] TestPage.fresh) toFeed
                    |> Expect.equal []
        , test "the browser's title does not count them" <|
            \_ ->
                apply [ loaded [ first, second ], toFeed ] TestPage.fresh
                    |> Expect.all
                        [ PageView.document >> .title >> Expect.equal "(1) docket"
                        , viewing >> feedTabReads "Feed (2)"
                        ]
        , test "\"Mark read\" is the last thing of an entry, below its title and text" <|
            \_ ->
                apply [ loaded [ first ], toFeed ] TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "feed-entry" ]
                    |> Query.children []
                    |> Query.index -1
                    |> Expect.all
                        [ Query.has [ tag "button", ariaLabel "Mark read Landed the first", exactText "Mark read" ]
                        , Query.hasNot [ text "Landed the first" ]
                        , Query.hasNot [ text "Text of the first" ]
                        ]
        ]


{-| Days are counted from 25 December 2026. The page's last reply is at 15:00 on
the 27th, and the offset is what the page reads of its clock.
-}
times : Test
times =
    describe "an entry shows its time, with the date when that is not today"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply
                            [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead row.offset)
                            , loaded [ { first | at = row.at } ]
                            , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (on 2 15 0))
                            , toFeed
                            ]
                            TestPage.fresh
                            |> viewing
                            |> Query.find [ dataPiece "feed-entry" ]
                            |> Expect.all
                                [ Query.has [ text row.shown ]
                                , Query.hasNot [ text row.absent ]
                                ]
            )
            [ { name = "today, the time alone", offset = 0, at = on 2 14 43, shown = "14:43", absent = "Dec" }
            , { name = "two days back", offset = 0, at = on 0 23 59, shown = "25 Dec 23:59", absent = "yesterday" }
            , { name = "the day before", offset = 0, at = on 1 23 59, shown = "26 Dec 23:59", absent = "yesterday" }
            , { name = "a zone ahead of UTC, where it is already today", offset = 120, at = on 1 23 30, shown = "01:30", absent = "Dec" }
            , { name = "a zone behind UTC, where it is still the day before", offset = -300, at = on 2 2 0, shown = "26 Dec 21:00", absent = "02:00" }
            ]
        )


names : Test
names =
    describe "an entry names its session and project"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply [ loaded [ row.entry ], toFeed ] TestPage.fresh
                            |> viewing
                            |> Query.find [ dataPiece "feed-entry" ]
                            |> Expect.all
                                [ \found -> Expect.all (List.map (\words -> Query.has [ text words ]) row.shown) found
                                , \found -> Expect.all (List.map (\words -> Query.hasNot [ text words ]) row.absent) found
                                ]
            )
            [ { name = "by the name the session had and the project's name, not its path"
              , entry = { first | name = "Fix fonts", session = "0f3a9c21-7b4e-4c1d-9a2e-5d6f7a8b9c0d", project = "/w/shop/.claude/worktrees/agent-1" }
              , shown = [ "Fix fonts", "shop" ]
              , absent = [ "0f3a9c21", "/w/shop", "agent-1" ]
              }
            , { name = "a session without a name by the first 8 characters of its id"
              , entry = { first | name = "", session = "0f3a9c21-7b4e-4c1d-9a2e-5d6f7a8b9c0d" }
              , shown = [ "0f3a9c21", "shop" ]
              , absent = [ "0f3a9c21-", "/w/shop" ]
              }
            ]
        )


noProject : Test
noProject =
    test "an entry of docket's about a device names docket and no project" <|
        \_ ->
            apply [ loaded [ { first | session = "", name = "docket", project = "", projectName = "" } ], toFeed ] TestPage.fresh
                |> viewing
                |> Query.find [ dataPiece "feed-entry" ]
                |> Query.find [ dataPart "about" ]
                |> Expect.all
                    [ Query.has [ exactText "docket" ]
                    , Query.findAll [ tag "span" ] >> Query.count (Expect.equal 2)
                    ]


texts : Test
texts =
    describe "an entry's title and text"
        [ test "the markdown is drawn whole, nothing folded" <|
            \_ ->
                apply
                    [ loaded
                        [ { first
                            | doc =
                                [ Paragraph [ Strong [ Text "20 px" ], Text " headings over 18 px" ]
                                , ListBlock { ordered = False, start = 1, items = [ { task = Nothing, blocks = [ Paragraph [ Text "a call we made" ] ] } ] }
                                , Paragraph [ Text (String.repeat 500 "long " ++ "end") ]
                                ]
                          }
                        ]
                    , toFeed
                    ]
                    TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "feed-entry" ]
                    |> Expect.all
                        [ Query.has [ tag "strong", exactText "20 px" ]
                        , Query.has [ tag "li", text "a call we made" ]
                        , Query.has [ text (String.repeat 500 "long " ++ "end") ]
                        , Query.hasNot [ tag "details" ]
                        ]
        , describe "a bead's id opens the bead with the project's whole path"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply
                                [ loaded
                                    [ { first
                                        | project = "/w/shop/.claude/worktrees/agent-1"
                                        , titleDoc = RichText.fromText "Landed shop-12 on main"
                                        , doc = RichText.fromText "It closes shop-13."
                                      }
                                    ]
                                , toFeed
                                ]
                                TestPage.fresh
                                |> viewing
                                |> Query.find [ dataPiece "feed-entry" ]
                                |> Query.find [ dataPart "bead-link", containing [ exactText row.bead ] ]
                                |> Event.simulate Event.click
                                |> Event.expect (Page.ModalsMsg (Modals.BeadOpened row.bead "/w/shop/.claude/worktrees/agent-1"))
                )
                [ { name = "in the title", bead = "shop-12" }
                , { name = "in the text", bead = "shop-13" }
                ]
            )
        , test "the bead's panel shows over the feed" <|
            \_ ->
                apply [ loaded [ first ], toFeed, Page.ModalsMsg (Modals.BeadOpened "shop-12" "/w/shop") ] TestPage.fresh
                    |> viewing
                    |> Expect.all
                        [ Query.has [ dataPiece "bead-panel" ]
                        , Query.has [ dataPiece "feed" ]
                        ]
        , test "names of files are plain text" <|
            \_ ->
                apply
                    [ loaded
                        [ { first
                            | titleDoc = RichText.fromText "Changed web/sw.js"
                            , doc =
                                [ Paragraph
                                    [ Text "See web/src/Main.elm:12 and "
                                    , Code "internal/board/feed.go"
                                    , Link Path "docs/decisions.md" [ Text "the decisions" ]
                                    ]
                                ]
                          }
                        ]
                    , toFeed
                    ]
                    TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "feed-entry" ]
                    |> Expect.all
                        [ Query.has [ text "web/src/Main.elm:12" ]
                        , Query.has [ text "the decisions" ]
                        , Query.hasNot [ dataPart "file-link" ]
                        ]
        ]



-- MARK READ


marking : Test
marking =
    describe "a press on \"Mark read\""
        [ test "takes that entry away at once and lowers the count" <|
            \_ ->
                apply [ loaded [ first, second ], toFeed ] TestPage.fresh
                    |> press "Landed the first"
                    |> viewing
                    |> Expect.all
                        [ entriesRead [ "Landed the second" ]
                        , feedTabReads "Feed (1)"
                        ]
        , test "on the last entry leaves \"Nothing to read\" and no count" <|
            \_ ->
                apply [ loaded [ first ], toFeed ] TestPage.fresh
                    |> press "Landed the first"
                    |> viewing
                    |> Expect.all
                        [ Query.has [ exactText "Nothing to read" ]
                        , feedTabReads "Feed"
                        ]
        , describe "keeps the entry away"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            pressed
                                |> apply row.msgs
                                |> viewing
                                |> Expect.all
                                    [ entriesRead [ "Landed the second" ]
                                    , feedTabReads "Feed (1)"
                                    ]
                )
                [ { name = "through a board that still has it while the press is out", msgs = [ loadedAt 1 [ first, second ] ] }
                , { name = "once docket took it, on a board from before that", msgs = [ TestPage.replyLanded "page-1:1" 2, loadedAt 1 [ first, second ] ] }
                , { name = "on the board that shows it read", msgs = [ TestPage.replyLanded "page-1:1" 2, loadedAt 2 [ second ] ] }
                ]
            )
        ]


sending : Test
sending =
    describe "a press not yet taken by docket"
        [ test "posts the entry's read with the page's headers and no body" <|
            \_ ->
                let
                    before : Page.Model
                    before =
                        apply [ loaded [ first, second ], toFeed ] TestPage.fresh
                in
                before
                    |> pressMsg "Landed the first"
                    |> Result.map (\( msg, _ ) -> Main.requestsFor before msg)
                    |> Result.map (TestPage.sameRequests [ readRequest "page-1" "page-1:1" "f9" ])
                    |> expectPressed
        , test "is sent again after a failure, under the same change id" <|
            \_ ->
                Main.requestsFor (apply [ TestPage.replyFailed "page-1:1" ] pressed) Page.RetryTicked
                    |> TestPage.sameRequests [ readRequest "page-1" "page-1:1" "f9" ]
        , describe "shows on the sync line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            pressed
                                |> apply row.msgs
                                |> viewing
                                |> Query.find [ dataPiece "sync" ]
                                |> Query.has [ text row.want ]
                )
                [ { name = "as sending", msgs = [], want = "Sending 1 change…" }
                , { name = "as waiting once an attempt failed", msgs = [ TestPage.replyFailed "page-1:1" ], want = "No connection: 1 change waits to send." }
                ]
            )
        , test "is kept over a reload, sent again, and its entry stays away" <|
            \_ ->
                reloaded
                    |> apply [ loaded [ first, second ] ]
                    |> Expect.all
                        [ viewing >> entriesRead [ "Landed the second" ]
                        , viewing >> feedTabReads "Feed (1)"
                        , \model ->
                            Main.requestsFor model Page.Started
                                |> List.take 1
                                |> TestPage.sameRequests [ readRequest "page-2" "page-1:1" "f9" ]
                        ]
        ]


refusals : Test
refusals =
    describe "a refused \"Mark read\""
        [ describe "brings the entry back with \"Not sent: \" and the reason"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs row.from
                                |> viewing
                                |> Expect.all
                                    [ entriesRead [ "Landed the first", "Landed the second" ]
                                    , feedTabReads "Feed (2)"
                                    , Query.findAll [ dataPiece "feed-entry" ]
                                        >> Expect.all
                                            [ Query.index 0 >> Query.has [ exactText "Not sent: disk full" ]
                                            , Query.index 1 >> Query.hasNot [ text "Not sent" ]
                                            ]
                                    ]
                )
                [ { name = "on the page that pressed", from = pressed, msgs = [ refused "disk full" ] }
                , { name = "after a reload, refused once the board is there", from = reloaded, msgs = [ loaded [ first, second ], refused "disk full" ] }
                , { name = "after a reload, refused before the board is there", from = reloaded, msgs = [ refused "disk full", loaded [ first, second ] ] }
                ]
            )
        , describe "of an entry already read elsewhere leaves it gone, with no word of it"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs row.from
                                |> viewing
                                |> Expect.all
                                    [ entriesRead [ "Landed the second" ]
                                    , feedTabReads "Feed (1)"
                                    , Query.hasNot [ text "unknown entry" ]
                                    ]
                )
                [ { name = "at once", from = pressed, msgs = [ refused "unknown entry f9" ] }
                , { name = "on the next board", from = pressed, msgs = [ refused "unknown entry f9", loadedAt 2 [ second ] ] }
                , { name = "after a reload, refused before the board is there", from = reloaded, msgs = [ refused "unknown entry f9", loadedAt 2 [ second ] ] }
                ]
            )
        ]


{-| c1 is picked on the threads, and then the first entry is marked read.
-}
undoing : Test
undoing =
    let
        picked : Page.Model
        picked =
            apply [ loaded [ first, second ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080") ] TestPage.fresh
    in
    describe "the page's undo"
        [ test "takes back the pick made before, not the \"Mark read\" docket took after it" <|
            \_ ->
                picked
                    |> apply [ TestPage.replyLanded "page-1:1" 2, toFeed ]
                    |> press "Landed the first"
                    |> apply [ TestPage.replyLanded "page-1:2" 3 ]
                    |> Expect.all
                        [ \model ->
                            Main.requestsFor model (Page.ThreadsMsg Threads.UndoKeyed)
                                |> TestPage.sameRequests [ Requests.undoRequest "page-1" "page-1:3" "c1" ]
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> viewing >> entriesRead [ "Landed the second" ]
                        ]
        , test "does not drop a \"Mark read\" still waiting behind the pick" <|
            \_ ->
                picked
                    |> apply [ toFeed ]
                    |> press "Landed the first"
                    |> apply [ Page.ThreadsMsg Threads.UndoKeyed ]
                    |> viewing
                    |> Expect.all
                        [ entriesRead [ "Landed the second" ]
                        , Query.find [ dataPiece "sync" ] >> Query.has [ text "Sending 3 changes…" ]
                        ]
        ]



-- REPORTS AND JSON


reports : Test
reports =
    test "a report filed on the Feed tab restores there, a marked entry still away" <|
        \_ ->
            case Decode.decodeValue Page.reportDecoder (TestPage.filedPage { x = 0, y = 0 } pressed) of
                Ok report ->
                    Main.init { flags | page = "page-2", report = Just "r1" }
                        |> Tuple.first
                        |> apply [ Page.ReportLoaded (Ok report) ]
                        |> viewing
                        |> Expect.all
                            [ entriesRead [ "Landed the second" ]
                            , feedTabReads "Feed (1)"
                            , Query.find [ dataPiece "tabs" ]
                                >> Query.find [ tag "a", attribute (Html.Attributes.href "/feed") ]
                                >> Query.has [ attribute (Html.Attributes.attribute "aria-current" "page") ]
                            ]

                Err error ->
                    Expect.fail (Decode.errorToString error)


boardJson : Test
boardJson =
    describe "the board's JSON"
        [ describe "is read with its feed"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Decode.decodeString Snapshot.decoder row.json
                                |> Result.map .feed
                                |> Expect.equal (Ok row.want)
                )
                [ { name = "an entry as docket serves it"
                  , json = """{"seq":2,"sessions":[],"feed":[{"id":"f1","at":1798382580000,"session":"s1","name":"Fix fonts","project":"/w/shop","projectName":"shop","title":"Landed","titleDoc":[],"doc":[]}]}"""
                  , want =
                        [ { id = "f1", at = Time.millisToPosix 1798382580000, session = "s1", name = "Fix fonts", project = "/w/shop", projectName = "shop", title = "Landed", titleDoc = [], doc = [] } ]
                  }
                , { name = "none in a board saved before the feed existed", json = """{"seq":2,"sessions":[]}""", want = [] }
                ]
            )
        , describe "written by the page reads back with the same feed"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                board : Snapshot.Snapshot
                                board =
                                    boardWith 1 [ first, second ]
                            in
                            Decode.decodeValue Snapshot.decoder (row.encode { board | sessions = [] })
                                |> Result.map .feed
                                |> Expect.equal (Ok [ first, second ])
                )
                [ { name = "whole", encode = Snapshot.encode }
                , { name = "with its cards by reference", encode = Snapshot.encodeByRef }
                ]
            )
        ]



-- THE FEED


entry : String -> String -> Snapshot.Entry
entry id title =
    { id = id
    , at = on 2 14 43
    , session = "s1"
    , name = "Fix fonts"
    , project = "/w/shop"
    , projectName = "shop"
    , title = "Landed " ++ title
    , titleDoc = RichText.fromText ("Landed " ++ title)
    , doc = RichText.fromText ("Text of " ++ title)
    }


first : Snapshot.Entry
first =
    entry "f9" "the first"


second : Snapshot.Entry
second =
    entry "f10" "the second"


third : Snapshot.Entry
third =
    entry "f11" "the third"


{-| That time, UTC, so many days after 2026-12-25.
-}
on : Int -> Int -> Int -> Time.Posix
on day hour minute =
    Time.millisToPosix (1798156800000 + ((day * 24 + hour) * 60 + minute) * 60000)


boardWith : Int -> List Snapshot.Entry -> Snapshot.Snapshot
boardWith seq feed =
    let
        board : Snapshot.Snapshot
        board =
            Fixtures.board
    in
    { board | seq = seq, prefixes = [ "shop" ], feed = feed }


loaded : List Snapshot.Entry -> Page.Msg
loaded =
    loadedAt 1


loadedAt : Int -> List Snapshot.Entry -> Page.Msg
loadedAt seq feed =
    TestPage.boardLoaded (boardWith seq feed)


changed : List Snapshot.Entry -> Page.Msg
changed feed =
    TestPage.boardChanged (boardWith 2 feed)



-- THE PAGE


toFeed : Page.Msg
toFeed =
    Page.TabOpened "feed"


{-| The feed with two entries, the first just marked read.
-}
pressed : Page.Model
pressed =
    apply [ loaded [ first, second ], toFeed ] TestPage.fresh
        |> press "Landed the first"


{-| The page loaded anew at /feed, finding what the writes of that press left.
-}
reloaded : Page.Model
reloaded =
    let
        before : Page.Model
        before =
            apply [ loaded [ first, second ], toFeed ] TestPage.fresh

        held : List Encode.Value
        held =
            List.foldl TestPage.storageWrite [] (SavedChanges.writes before.sync (press "Landed the first" before).sync)
    in
    Main.init { flags | page = "page-2", view = "feed", unsent = Just (Encode.encode 0 (Encode.list identity held)) }
        |> Tuple.first


{-| The message the drawn "Mark read" of that title sends, with the model after it.
-}
pressMsg : String -> Page.Model -> Result String ( Page.Msg, Page.Model )
pressMsg title model =
    viewing model
        |> Query.findAll [ tag "button", ariaLabel ("Mark read " ++ title) ]
        |> Query.first
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\msg -> ( msg, apply [ msg ] model ))


{-| The model after that press; unchanged when the page draws no such button.
-}
press : String -> Page.Model -> Page.Model
press title model =
    pressMsg title model
        |> Result.map Tuple.second
        |> Result.withDefault model


expectPressed : Result String Expectation -> Expectation
expectPressed result =
    case result of
        Ok expectation ->
            expectation

        Err error ->
            Expect.fail error


refused : String -> Page.Msg
refused why =
    TestPage.replyRefused "page-1:1" why


readRequest : String -> String -> String -> Requests.Request
readRequest page changeId id =
    let
        other : Requests.Request
        other =
            Requests.undoRequest page changeId "c1"
    in
    { other | url = "/api/feed/" ++ id ++ "/read", body = Nothing }


feedTabReads : String -> Query.Single msg -> Expectation
feedTabReads name =
    Query.find [ dataPiece "tabs" ]
        >> Query.find [ tag "a", attribute (Html.Attributes.href "/feed") ]
        >> Query.has [ exactText name ]


{-| The section draws one entry for each of these titles, in this order.
-}
entriesRead : List String -> Query.Single msg -> Expectation
entriesRead titles =
    Query.find [ dataPiece "feed" ]
        >> Query.findAll [ dataPiece "feed-entry" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length titles))
                :: List.indexedMap (\place title -> Query.index place >> Query.has [ text title ]) titles
            )


ariaLabel : String -> Selector
ariaLabel label =
    attribute (Html.Attributes.attribute "aria-label" label)
