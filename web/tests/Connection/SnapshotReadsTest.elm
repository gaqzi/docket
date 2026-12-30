module Connection.SnapshotReadsTest exposing (suite)

import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect
import Fixtures exposing (card, emptyBoard)
import Html.Attributes
import Http
import Main
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, id, tag, text)
import TestPage exposing (apply, flags, update, viewing)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (changed, loaded, session, sessionIn, typed, unit, withBoard)


suite : Test
suite =
    describe "SnapshotReads"
        [ test "a new ask shows within 3 seconds: the poll interval is at most 1.5 s, two polls" <|
            \_ ->
                SnapshotReads.pollInterval
                    |> Expect.atMost 1500
        , test "a board with the same seq as the current one leaves the page's model unchanged" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | seq = 1 }) withBoard
                    |> Page.encodeModel
                    |> Expect.equal (Page.encodeModel withBoard)
        , test "a board with the same seq but different units replaces the units" <|
            \_ ->
                withBoard
                    |> update (Page.TabOpened "work")
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 1, units = [ unit ], sessions = [ session [ card ] ] })
                    |> viewing
                    |> Query.has [ id "work", text "dk-9" ]
        , test "a board with a higher seq replaces the board" <|
            \_ ->
                withBoard
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 2, sessions = [ session [ { card | id = "c9" } ] ] })
                    |> viewing
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a board with a lower seq replaces the board" <|
            \_ ->
                withBoard
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 0, sessions = [ session [ { card | id = "c9" } ] ] })
                    |> viewing
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a typed answer survives a board with a new seq" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 2, sessions = [ session [ card ] ] })
                    |> viewing
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "one failed poll leaves the board as it was, makes no request and shows no error" <|
            \_ ->
                let
                    failed : Page.Msg
                    failed =
                        TestPage.boardLoadedWith Nothing (Err Http.NetworkError)
                in
                Expect.all
                    [ \m -> update failed m |> .board |> Expect.equal m.board
                    , \m -> Main.requestsFor m failed |> Expect.equal []
                    , \m -> update failed m |> viewing |> Query.hasNot [ text "rror" ]
                    ]
                    withBoard
        , describe "the board's tag"
            [ test "before any board loaded, every board request is unconditional" <|
                \_ ->
                    Expect.all
                        [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing, Requests.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing ]
                        ]
                        (Main.init { flags | page = "page-1" } |> Tuple.first)
            , test "once a board loaded with a tag, Started, Tick and a change's reply all send it" <|
                \_ ->
                    Expect.all
                        [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\""), Requests.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        , \m -> requestsOnLanded m |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        withTaggedBoard
            , test "a later board replaces the tag" <|
                \_ ->
                    update (TestPage.boardLoadedWith (Just "\"t2\"") (Ok { emptyBoard | seq = 2 })) withTaggedBoard
                        |> (\m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick))
                        |> Expect.equal [ Requests.boardRequest "page-1" 2 (Just "\"t2\"") ]
            , test "a board loaded without a tag clears it" <|
                \_ ->
                    update (TestPage.boardLoadedWith Nothing (Ok { emptyBoard | seq = 2 })) withTaggedBoard
                        |> (\m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick))
                        |> Expect.equal [ Requests.boardRequest "page-1" 2 Nothing ]
            , test "a failed board request leaves the board and its tag as they were" <|
                \_ ->
                    let
                        failed : Page.Model
                        failed =
                            update (TestPage.boardLoadedWith Nothing (Err Http.NetworkError)) withTaggedBoard
                    in
                    Expect.all
                        [ \m -> m.board |> Expect.equal withTaggedBoard.board
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        failed
            , test "BoardUnchanged changes nothing, makes no request and keeps the tag" <|
                \_ ->
                    let
                        unchanged : Page.Model
                        unchanged =
                            update (Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged) withTaggedBoard
                    in
                    Expect.all
                        [ \m -> Page.encodeModel m |> Expect.equal (Page.encodeModel withTaggedBoard)
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged) |> Expect.equal []
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        unchanged
            ]
        , describe "a changes reply"
            (List.map mergeRow mergeRows
                ++ [ test "a new card and a new session's card are drawn, and a card that arrives sent is not" <|
                        \_ ->
                            changed [ session [ { card | id = "c2", status = Sent }, { card | id = "c4" } ], sessionIn "s2" "/work/shop" [ { card | id = "c5" } ] ] twoSessions
                                |> viewing
                                |> Expect.all
                                    [ Query.has [ id "card-c1" ]
                                    , Query.hasNot [ id "card-c2" ]
                                    , Query.has [ id "card-c3" ]
                                    , Query.has [ id "card-c4" ]
                                    , Query.has [ id "card-c5" ]
                                    ]
                   , test "typed text, focus and typing on a card the changes leave out are kept" <|
                        \_ ->
                            changed [ session [ { card | id = "c2", status = Answered, answer = "8080" } ] ] typingOnTwo
                                |> focusAndTyped
                                |> Expect.equal ( Just "c1", Just "c1", Dict.fromList [ ( "c1", "half an answer" ) ] )
                   , test "a focused card that arrives withdrawn loses the focus, the typing and its typed text" <|
                        \_ ->
                            changed [ session [ { card | id = "c1", status = Withdrawn } ] ] typingOnTwo
                                |> focusAndTyped
                                |> Expect.equal ( Nothing, Nothing, Dict.empty )
                   , test "a pending scroll to the focused card is done with" <|
                        \_ ->
                            twoSessions
                                |> update (Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080"))
                                |> changed [ session [ { card | id = "c4" } ] ]
                                |> .threads
                                |> .scrollPending
                                |> Expect.equal False
                   , test "the next requests ask for the changes since its seq, with its tag" <|
                        \_ ->
                            update (TestPage.boardChangedWith (Just "\"t2\"") { emptyBoard | seq = 4 }) withTaggedBoard
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ Requests.boardRequest "page-1" 4 (Just "\"t2\""), Requests.backlogRequest "page-1" ]
                                    , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 4 (Just "\"t2\"") ]
                                    , \m -> requestsOnLanded m |> Expect.equal [ Requests.boardRequest "page-1" 4 (Just "\"t2\"") ]
                                    ]
                   , test "it makes no request of its own" <|
                        \_ ->
                            Main.requestsFor withTaggedBoard (TestPage.boardChangedWith (Just "\"t2\"") { emptyBoard | seq = 4 })
                                |> Expect.equal []
                   , test "one with a lower seq than the page's is stale and changes neither the board nor the tag" <|
                        \_ ->
                            update (TestPage.boardChangedWith (Just "\"t0\"") { emptyBoard | seq = 0, prefixes = [ "bl" ], sessions = [ session [ { card | status = Sent } ] ] }) withTaggedBoard
                                |> Expect.all
                                    [ \m -> Page.encodeModel m |> Expect.equal (Page.encodeModel withTaggedBoard)
                                    , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 1 (Just "\"t1\"") ]
                                    ]
                   ]
            )
        , describe "a whole board at the page's seq, with its units and prefixes"
            (List.map sameSeqRow
                [ { name = "replaces the board when its tag differs", tag = Just "\"t2\"", want = [ "c9" ] }
                , { name = "is ignored when its tag is the same", tag = Just "\"t1\"", want = [ "c1" ] }
                , { name = "is ignored when it has no tag", tag = Nothing, want = [ "c1" ] }
                ]
            )
        , test "a whole board without the focused card clears focus, typing and its typed text, and keeps other typed text" <|
            \_ ->
                typingOnTwo
                    |> update (Page.ThreadsMsg (Threads.TypedChanged "c2" "another answer"))
                    |> loaded [ session [ { card | id = "c2" } ] ]
                    |> focusAndTyped
                    |> Expect.equal ( Nothing, Nothing, Dict.fromList [ ( "c2", "another answer" ) ] )
        , test "a poll tick makes the board request with the page id" <|
            \_ ->
                Main.requestsFor (Main.init { flags | page = "page-1" } |> Tuple.first) (Page.SnapshotReadsMsg SnapshotReads.Tick)
                    |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing ]
        , test "the page loads the board on start with the page id it was given" <|
            \_ ->
                Main.requestsFor (Main.init { flags | page = "page-1" } |> Tuple.first) Page.Started
                    |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing, Requests.backlogRequest "page-1" ]
        ]


{-| The requests set off when the page's first change, a Later on c1, lands.
-}
requestsOnLanded : Page.Model -> List Requests.Request
requestsOnLanded before =
    Main.requestsFor
        (update (Page.ThreadsMsg (Threads.LaterPressed "c1")) before)
        (TestPage.replyLanded "page-1:1" 5)


withTaggedBoard : Page.Model
withTaggedBoard =
    update (TestPage.boardLoadedWith (Just "\"t1\"") (Ok { emptyBoard | seq = 1, sessions = [ session [ card ] ] })) (Main.init { flags | page = "page-1" } |> Tuple.first)


twoSessionsBoard : Snapshot.Snapshot
twoSessionsBoard =
    { emptyBoard
        | seq = 3
        , prefixes = [ "dk" ]
        , units = [ unit ]
        , sessions =
            [ session [ card, { card | id = "c2" } ]
            , sessionIn "s3" "/work/blog" [ { card | id = "c3" } ]
            ]
    }


twoSessions : Page.Model
twoSessions =
    update (TestPage.boardLoaded twoSessionsBoard) TestPage.fresh


typingOnTwo : Page.Model
typingOnTwo =
    apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" "half an answer") ] twoSessions


focusAndTyped : Page.Model -> ( Maybe String, Maybe String, Dict.Dict String String )
focusAndTyped m =
    ( TestPage.focusedThread m, m.threads.typing, m.threads.typed )


type alias MergeRow =
    { name : String
    , changes : Snapshot.Snapshot
    , want : Snapshot.Snapshot
    }


mergeRow : MergeRow -> Test
mergeRow row =
    test row.name <|
        \_ ->
            update (TestPage.boardChanged row.changes) twoSessions
                |> .board
                |> Expect.equal row.want


mergeRows : List MergeRow
mergeRows =
    let
        base : Snapshot.Snapshot
        base =
            twoSessionsBoard

        answered : Snapshot.Card
        answered =
            { card | id = "c2", status = Answered, answer = "8080" }

        blog : List Snapshot.Card -> Snapshot.Session
        blog cards =
            sessionIn "s3" "/work/blog" cards
    in
    [ { name = "replaces a changed card by its id, where it stands, and keeps the others"
      , changes = { base | seq = 4, sessions = [ session [ answered ] ] }
      , want = { base | seq = 4, sessions = [ session [ card, answered ], blog [ { card | id = "c3" } ] ] }
      }
    , { name = "appends a new card after its session's cards"
      , changes = { base | seq = 4, sessions = [ blog [ { card | id = "c4" } ] ] }
      , want = { base | seq = 4, sessions = [ session [ card, { card | id = "c2" } ], blog [ { card | id = "c3" }, { card | id = "c4" } ] ] }
      }
    , { name = "appends a new session after the sessions it has"
      , changes = { base | seq = 4, sessions = [ sessionIn "s2" "/work/shop" [ { card | id = "c4" } ] ] }
      , want = { base | seq = 4, sessions = base.sessions ++ [ sessionIn "s2" "/work/shop" [ { card | id = "c4" } ] ] }
      }
    , { name = "at the page's own seq replaces the units and prefixes and keeps every card"
      , changes = { emptyBoard | seq = 3, prefixes = [ "bl" ], units = [ { unit | unit = "dk-10" } ] }
      , want = { base | prefixes = [ "bl" ], units = [ { unit | unit = "dk-10" } ] }
      }
    , { name = "with no units and no prefixes empties both"
      , changes = { emptyBoard | seq = 4, prefixes = [], units = [] }
      , want = { base | seq = 4, home = "", running = [], prefixes = [], units = [] }
      }
    ]


sameSeqRow : { name : String, tag : Maybe String, want : List String } -> Test
sameSeqRow row =
    test row.name <|
        \_ ->
            update (TestPage.boardLoadedWith row.tag (Ok { emptyBoard | seq = 1, sessions = [ session [ { card | id = "c9" } ] ] })) withTaggedBoard
                |> .board
                |> .sessions
                |> List.concatMap .cards
                |> List.map .id
                |> Expect.equal row.want
