module State.Changes.SessionMessagesTest exposing (suite)

import Connection.Requests as Requests
import Expect
import Fixtures exposing (emptyBoard)
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import State.Changes.Change as Change
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.SavedChanges as SavedChanges
import State.Changes.SessionMessages as SessionMessages
import State.Changes.SyncFixtures exposing (storedChange)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import TestPage


suite : Test
suite =
    describe "SessionMessages"
        [ messageSuite ]


messageSuite : Test
messageSuite =
    describe "messages to a session, and the dismissing of them"
        [ describe "are changes, sent now when nothing is ahead"
            (List.map
                (\( title, add, want ) ->
                    test title <|
                        \_ ->
                            ( add UnsentChanges.empty |> Tuple.second |> Maybe.map sentAs
                            , add (queued [ "ahead" ]) |> Tuple.second |> Maybe.map sentAs
                            )
                                |> Expect.equal ( Just ( "page-1:1", want ), Nothing )
                )
                [ ( "a message", TestPage.sendMessage "page-1" (toS1 "one"), Change.Message (toS1 "one") )
                , ( "a Dismiss", TestPage.dismissMessages "page-1" "s1", Change.Dismiss { session = "s1" } )
                ]
            )
        , describe "go to docket as their own requests"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            let
                                base : Page.Model
                                base =
                                    TestPage.fresh
                            in
                            Main.requestsFor { base | sync = replied 1 Change.Failed emptyBoard queue } Page.RetryTicked
                                |> Expect.equal [ want ]
                )
                [ ( "a message posts its text", queued [ "one" ], Requests.messageRequest "page-1" "page-1:1" "s1" "one" )
                , ( "a Dismiss is a remove that names no card", dismissed UnsentChanges.empty, Requests.removeRequest "page-1" "page-1:1" "s1" [] )
                ]
            )
        , describe "are written to storage and sent by a page that reads them back"
            (List.map
                (\( title, add, kind ) ->
                    test title <|
                        \_ ->
                            let
                                ( queue, made ) =
                                    add UnsentChanges.empty

                                written : List Encode.Value
                                written =
                                    SavedChanges.writes UnsentChanges.empty queue
                                        |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
                            in
                            ( List.map (Decode.decodeValue (Decode.at [ "action", "type" ] Decode.string)) written
                            , UnsentChanges.toSend (SavedChanges.fromStorage (Encode.encode 0 (Encode.list identity written)))
                            )
                                |> Expect.equal ( [ Ok kind ], made )
                )
                [ ( "a message", TestPage.sendMessage "page-1" (toS1 "one\ntwo"), "message" )
                , ( "a Dismiss", TestPage.dismissMessages "page-1" "s1", "dismiss" )
                ]
            )
        , test "a Dismiss stored with the batches it named is still sent" <|
            \_ ->
                SavedChanges.fromStorage
                    (Encode.encode 0
                        (Encode.list identity
                            [ storedChange 1
                                ""
                                [ ( "type", Encode.string "dismiss" ), ( "session", Encode.string "s1" ), ( "batches", Encode.list Encode.string [ "b1" ] ) ]
                                { status = Open, answer = "" }
                            ]
                        )
                    )
                    |> UnsentChanges.toSend
                    |> Maybe.map sentAs
                    |> Expect.equal (Just ( "page-1:1", Change.Dismiss { session = "s1" } ))
        , describe "the encoded queue decodes to the one saved"
            (List.map
                (\( title, saved ) ->
                    test title <|
                        \_ ->
                            SavedChanges.encode saved
                                |> Maybe.map (Decode.decodeValue UnsentChanges.decoder)
                                |> Expect.equal (Just (Ok saved))
                )
                [ ( "with a pending message and Dismiss", queued [ "one" ] |> dismissed )
                , ( "with a landed message", queued [ "one" ] |> replied 1 (Change.Landed 2) goneBoard )
                , ( "with a refused message", queued [ "one" ] |> replied 1 (Change.Refused "unknown session s1") goneBoard )
                , ( "with a refused Dismiss", dismissed UnsentChanges.empty |> replied 1 (Change.Refused "disk full") goneBoard )
                , ( "with a refused message's place behind a held and a landed one"
                  , queued [ "landed", "refused" ]
                        |> replied 1 (Change.Landed 2) goneBoard
                        |> replied 2 (Change.Refused "too long") goneBoard
                  )
                , ( "with a pending remove pressed on Work", removeQueued True )
                , ( "with a refused remove pressed on Work", removeQueued True |> replied 1 (Change.Refused "disk full") goneBoard )
                ]
            )
        , describe "a removal says where its remove was pressed"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            TestPage.removals goneBoard queue
                                |> Expect.equal [ want ]
                )
                [ ( "pending, pressed on Work", removeQueued True, removalOfS1 True Nothing True )
                , ( "pending, pressed on a stack", removeQueued False, removalOfS1 True Nothing False )
                , ( "refused, pressed on Work"
                  , removeQueued True |> replied 1 (Change.Refused "disk full") goneBoard
                  , removalOfS1 False (Just "disk full") True
                  )
                , ( "refused, pressed on a stack"
                  , removeQueued False |> replied 1 (Change.Refused "disk full") goneBoard
                  , removalOfS1 False (Just "disk full") False
                  )
                ]
            )
        , test "a refused remove pressed on a stack goes once the session, gone on under a new id, has a later board with a card under its former id" <|
            \_ ->
                let
                    held : Snapshot.Session
                    held =
                        Fixtures.session [ Fixtures.card ]

                    base : Snapshot.Running
                    base =
                        Fixtures.running "s2"

                    later : Snapshot.Snapshot
                    later =
                        messageBoard 2 [ { base | formerly = [ "s1" ] } ] [ { held | session = "s1" } ]
                in
                removeQueued False
                    |> replied 1 (Change.Refused "unknown session s1") goneBoard
                    |> UnsentChanges.boardShown later
                    |> TestPage.removals later
                    |> Expect.equal []
        , test "a queued remove and a refused one saved without where they were pressed read as pressed on a stack" <|
            \_ ->
                """{"made":1,"pending":[{"id":"page-1:1","card":"","action":{"type":"remove","session":"s1","name":"Fix fonts","project":"shop","cards":[]},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}}],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"removeRefusals":{"s2":{"name":"x","project":"p","why":"no","seq":1}}}"""
                    |> Decode.decodeString UnsentChanges.decoder
                    |> Result.map (TestPage.removals goneBoard)
                    |> Expect.equal
                        (Ok
                            [ removalOfS1 True Nothing False
                            , { session = "s2", name = "x", project = "p", unsent = False, refused = Just "no", onWork = False }
                            ]
                        )
        , test "a queue saved before messages still decodes, with none" <|
            \_ ->
                """{"made":1,"pending":[],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"removeRefusals":{"s2":{"name":"x","project":"p","why":"no","seq":1}}}"""
                    |> Decode.decodeString UnsentChanges.decoder
                    |> Result.map (TestPage.messages emptyBoard)
                    |> Expect.equal (Ok [])
        , describe "a message docket holds reads by what the board says of its session"
            (List.map
                (\( title, ( running, replacedBy ), state ) ->
                    test title <|
                        \_ ->
                            let
                                held : Snapshot.Session
                                held =
                                    sessionHolding "s1" [ ( "b1", "one" ) ]
                            in
                            TestPage.messages (messageBoard 1 running [ { held | replacedBy = replacedBy } ]) UnsentChanges.empty
                                |> Expect.equal [ onBoard "s1" "one" state ]
                )
                [ ( "not picked up yet while its running line takes messages", ( [ takingAs "s1" ], Nothing ), SessionMessages.NotPickedUp )
                , ( "ended when its running line takes none", ( [ Fixtures.running "s1" ], Nothing ), SessionMessages.EndedBefore Nothing )
                , ( "ended when no running session has its id", ( [], Nothing ), SessionMessages.EndedBefore Nothing )
                , ( "ended when its id is only a running session's former one", ( [ formerlyS1 ], Nothing ), SessionMessages.EndedBefore Nothing )
                , ( "replaced when it has a successor", ( [], Just "s3" ), SessionMessages.ReplacedBefore Nothing )
                ]
            )
        , test "a message not taken yet is unsent, under the name and project it was sent with" <|
            \_ ->
                TestPage.messages emptyBoard (queued [ "one" ])
                    |> Expect.equal [ mine "one" SessionMessages.MessageUnsent ]
        , test "messages stand in the order sent: a refused one before one sent after it that docket took" <|
            \_ ->
                let
                    board : Snapshot.Snapshot
                    board =
                        messageBoard 1 [ takingAs "s1" ] [ sessionHolding "s1" [ ( "b0", "zero" ) ] ]
                in
                queued [ "refused", "landed", "pending" ]
                    |> replied 1 (Change.Refused "too long") board
                    |> replied 2 (Change.Landed 5) board
                    |> TestPage.messages board
                    |> Expect.equal
                        [ onBoard "s1" "zero" SessionMessages.NotPickedUp
                        , mine "refused" (SessionMessages.MessageRefused "page-1:1" "too long")
                        , mine "landed" SessionMessages.NotPickedUp
                        , mine "pending" SessionMessages.MessageUnsent
                        ]
        , describe "the board's messages stand by the number of their batch, whichever session holds them"
            (List.map
                (\( title, ( former, current ), want ) ->
                    test title <|
                        \_ ->
                            TestPage.messages
                                (messageBoard 1 [ formerlyS1 ] [ sessionHolding "new" [ ( current, "second" ) ], sessionHolding "s1" [ ( former, "first" ) ] ])
                                UnsentChanges.empty
                                |> Expect.equal want
                )
                [ ( "one held under a former id before a later one under the new id"
                  , ( "b1", "b2" )
                  , [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing), onBoard "new" "second" SessionMessages.NotPickedUp ]
                  )
                , ( "b2 before b10"
                  , ( "b2", "b10" )
                  , [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing), onBoard "new" "second" SessionMessages.NotPickedUp ]
                  )
                ]
            )
        , test "a refused message keeps its place once the board shows the one sent after it" <|
            \_ ->
                let
                    before : Snapshot.Snapshot
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Snapshot.Snapshot
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "later", "page-1:2" ) ] ]
                in
                queued [ "refused", "later" ]
                    |> replied 1 (Change.Refused "too long") before
                    |> replied 2 (Change.Landed 2) before
                    |> UnsentChanges.boardShown after
                    |> TestPage.messages after
                    |> Expect.equal
                        [ mine "refused" (SessionMessages.MessageRefused "page-1:1" "too long")
                        , onBoard "s1" "later" SessionMessages.NotPickedUp
                        ]
        , test "a refused message stands behind one that had landed unshown when it was refused, also once the board shows that one" <|
            \_ ->
                let
                    before : Snapshot.Snapshot
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Snapshot.Snapshot
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "landed", "page-1:1" ) ] ]

                    queue : UnsentChanges.Queue
                    queue =
                        queued [ "landed", "refused" ]
                            |> replied 1 (Change.Landed 2) before
                            |> replied 2 (Change.Refused "too long") before
                in
                ( TestPage.messages before queue, TestPage.messages after (UnsentChanges.boardShown after queue) )
                    |> Expect.equal
                        ( [ mine "landed" SessionMessages.NotPickedUp, mine "refused" (SessionMessages.MessageRefused "page-1:2" "too long") ]
                        , [ onBoard "s1" "landed" SessionMessages.NotPickedUp, mine "refused" (SessionMessages.MessageRefused "page-1:2" "too long") ]
                        )
        , test "a refused message saved with no place stands before every message of the board" <|
            \_ ->
                """{"made":1,"pending":[],"landed":[],"past":[],"refusals":{},"sendRefusals":{},"wait":0,"failures":0,"paused":false,"refusedMessages":[{"change":{"id":"page-1:1","card":"","action":{"type":"message","session":"s1","name":"Fix fonts","project":"shop","text":"refused"},"before":{"status":"open","answer":""},"shows":{"status":"open","answer":""}},"why":"too long"}]}"""
                    |> Decode.decodeString UnsentChanges.decoder
                    |> Result.map (UnsentChanges.boardShown goneBoard >> TestPage.messages goneBoard)
                    |> Expect.equal
                        (Ok
                            [ mine "refused" (SessionMessages.MessageRefused "page-1:1" "too long")
                            , onBoard "s1" "one" (SessionMessages.EndedBefore Nothing)
                            , onBoard "s1" "two" (SessionMessages.EndedBefore Nothing)
                            , otherMessage
                            ]
                        )
        , describe "a message the board holds under its change id, its reply not yet seen by the board, shows once and goes when claimed"
            (List.map
                (\( title, outcome ) ->
                    test title <|
                        \_ ->
                            let
                                holding : Snapshot.Snapshot
                                holding =
                                    messageBoard 2 [ takingAs "s1" ] [ sessionSent "s1" [ ( "b1", "one", "page-1:1" ) ] ]

                                claimed : Snapshot.Snapshot
                                claimed =
                                    messageBoard 3 [ takingAs "s1" ] []

                                shown : UnsentChanges.Queue
                                shown =
                                    queued [ "one" ] |> replied 1 outcome emptyBoard |> UnsentChanges.boardShown holding
                            in
                            ( TestPage.messages holding shown, TestPage.messages claimed (UnsentChanges.boardShown claimed shown) )
                                |> Expect.equal ( [ onBoard "s1" "one" SessionMessages.NotPickedUp ], [] )
                )
                [ ( "with the reply lost", Change.Failed )
                , ( "with the message landed", Change.Landed 9 )
                ]
            )
        , test "a landed message stands until the board shows it, and then once" <|
            \_ ->
                let
                    before : Snapshot.Snapshot
                    before =
                        messageBoard 1 [ takingAs "s1" ] []

                    after : Snapshot.Snapshot
                    after =
                        messageBoard 2 [ takingAs "s1" ] [ sessionHolding "s1" [ ( "b1", "one" ) ] ]

                    landedOne : UnsentChanges.Queue
                    landedOne =
                        queued [ "one" ] |> replied 1 (Change.Landed 2) before
                in
                ( TestPage.messages before landedOne, TestPage.messages after (UnsentChanges.boardShown after landedOne) )
                    |> Expect.equal ( [ mine "one" SessionMessages.NotPickedUp ], [ onBoard "s1" "one" SessionMessages.NotPickedUp ] )
        , test "a stored message refused before the first board is shown, and not held for one" <|
            \_ ->
                let
                    refusedOne : UnsentChanges.Queue
                    refusedOne =
                        readBack [ "one" ]
                            |> replied 1 (Change.Refused "too long") emptyBoard

                    ( placed, gone ) =
                        UnsentChanges.placeRefusals emptyBoard refusedOne
                in
                ( TestPage.messages emptyBoard refusedOne, TestPage.messages emptyBoard placed, gone )
                    |> Expect.equal
                        ( [ mine "one" (SessionMessages.MessageRefused "page-1:1" "too long") ]
                        , [ mine "one" (SessionMessages.MessageRefused "page-1:1" "too long") ]
                        , []
                        )
        , describe "a stored message refused before the first board takes its place from that board"
            (List.map
                (\( title, ( texts, replies, held ), want ) ->
                    test title <|
                        \_ ->
                            let
                                first : Snapshot.Snapshot
                                first =
                                    messageBoard 2 [] [ sessionSent "s1" held ]
                            in
                            readBack texts
                                |> replies
                                |> UnsentChanges.boardShown first
                                |> TestPage.messages first
                                |> Expect.equal want
                )
                [ ( "behind one docket already held"
                  , ( [ "second" ]
                    , replied 1 (Change.Refused "too long") emptyBoard
                    , [ ( "b1", "first", "" ) ]
                    )
                  , [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                    , mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                    ]
                  )
                , ( "ahead of a stored one sent after it that docket took before that board"
                  , ( [ "second", "third" ]
                    , replied 1 (Change.Refused "too long") emptyBoard >> replied 2 (Change.Landed 2) emptyBoard
                    , [ ( "b1", "first", "" ), ( "b2", "third", "page-1:2" ) ]
                    )
                  , [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                    , mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (SessionMessages.EndedBefore Nothing)
                    ]
                  )
                , ( "ahead of one sent after it that the board holds, its reply not yet in"
                  , ( [ "second", "third" ]
                    , replied 1 (Change.Refused "too long") emptyBoard
                    , [ ( "b1", "first", "" ), ( "b2", "third", "page-1:2" ) ]
                    )
                  , [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                    , mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (SessionMessages.EndedBefore Nothing)
                    ]
                  )
                , ( "ahead of all when the board holds only one sent after it"
                  , ( [ "second", "third" ]
                    , replied 1 (Change.Refused "too long") emptyBoard >> replied 2 (Change.Landed 2) emptyBoard
                    , [ ( "b1", "third", "page-1:2" ) ]
                    )
                  , [ mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                    , onBoard "s1" "third" (SessionMessages.EndedBefore Nothing)
                    ]
                  )
                , ( "behind one docket took before the refusal, which does not count as sent after it"
                  , ( [ "zero", "second" ]
                    , replied 1 (Change.Landed 2) emptyBoard >> replied 2 (Change.Refused "too long") emptyBoard
                    , [ ( "b1", "zero", "page-1:1" ), ( "b2", "first", "" ) ]
                    )
                  , [ onBoard "s1" "zero" (SessionMessages.EndedBefore Nothing)
                    , onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                    , mine "second" (SessionMessages.MessageRefused "page-1:2" "too long")
                    ]
                  )
                ]
            )
        , test "a later board with a newer message leaves a refused message where the first board put it" <|
            \_ ->
                let
                    first : Snapshot.Snapshot
                    first =
                        messageBoard 2 [] [ sessionSent "s1" [ ( "b1", "first", "" ) ] ]

                    later : Snapshot.Snapshot
                    later =
                        messageBoard 3 [] [ sessionSent "s1" [ ( "b1", "first", "" ), ( "b5", "newer", "page-2:1" ) ] ]
                in
                readBack [ "second" ]
                    |> replied 1 (Change.Refused "too long") emptyBoard
                    |> UnsentChanges.boardShown first
                    |> UnsentChanges.boardShown later
                    |> TestPage.messages later
                    |> Expect.equal
                        [ onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                        , mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                        , onBoard "s1" "newer" (SessionMessages.EndedBefore Nothing)
                        ]
        , test "a refused message saved before a board placed it is not moved by one shown after it is read back" <|
            \_ ->
                let
                    first : Snapshot.Snapshot
                    first =
                        messageBoard 2 [] [ sessionSent "s1" [ ( "b1", "first", "" ) ] ]
                in
                readBack [ "second" ]
                    |> replied 1 (Change.Refused "too long") emptyBoard
                    |> SavedChanges.encode
                    |> Maybe.map (Decode.decodeValue UnsentChanges.decoder >> Result.map (UnsentChanges.boardShown first >> TestPage.messages first))
                    |> Expect.equal
                        (Just
                            (Ok
                                [ mine "second" (SessionMessages.MessageRefused "page-1:1" "too long")
                                , onBoard "s1" "first" (SessionMessages.EndedBefore Nothing)
                                ]
                            )
                        )
        , describe "a refused message stays until its own Dismiss"
            (List.map
                (\( title, after, want ) ->
                    test title <|
                        \_ ->
                            queued [ "one", "two" ]
                                |> replied 1 (Change.Refused "no") emptyBoard
                                |> replied 2 (Change.Refused "not now") emptyBoard
                                |> after
                                |> TestPage.messages emptyBoard
                                |> Expect.equal want
                )
                [ ( "which takes that one only", UnsentChanges.dropRefusedMessage "page-1:1", [ mine "two" (SessionMessages.MessageRefused "page-1:2" "not now") ] )
                , ( "over a board that does not hold its session", UnsentChanges.boardShown emptyBoard, [ mine "one" (SessionMessages.MessageRefused "page-1:1" "no"), mine "two" (SessionMessages.MessageRefused "page-1:2" "not now") ] )
                , ( "over a whole board from another log", UnsentChanges.forgetLog, [ mine "one" (SessionMessages.MessageRefused "page-1:1" "no"), mine "two" (SessionMessages.MessageRefused "page-1:2" "not now") ] )
                ]
            )
        , describe "a Dismiss, or a Remove, of the session"
            (List.map
                (\( title, queue, want ) ->
                    test title <|
                        \_ ->
                            ( TestPage.messages goneBoard queue, TestPage.removals goneBoard queue )
                                |> Expect.equal ( want, [] )
                )
                [ ( "hides its messages while the Dismiss is pending, and no other session's", dismissed UnsentChanges.empty, [ otherMessage ] )
                , ( "hides them once the Dismiss has landed and the board does not show it", dismissed UnsentChanges.empty |> replied 1 (Change.Landed 2) goneBoard, [ otherMessage ] )
                , ( "does not hide one sent after it", dismissed UnsentChanges.empty |> sendAlso "after", [ otherMessage, mine "after" SessionMessages.MessageUnsent ] )
                , ( "does not hide one sent after it, both landed"
                  , dismissed UnsentChanges.empty
                        |> sendAlso "after"
                        |> replied 1 (Change.Landed 2) goneBoard
                        |> replied 2 (Change.Landed 3) goneBoard
                  , [ otherMessage, mine "after" (SessionMessages.EndedBefore Nothing) ]
                  )
                , ( "hides a landed message taken before it"
                  , queued [ "one" ]
                        |> replied 1 (Change.Landed 2) goneBoard
                        |> dismissed
                        |> replied 2 (Change.Landed 3) goneBoard
                  , [ otherMessage ]
                  )
                , ( "brings them back with the reason when the Dismiss is refused"
                  , dismissed UnsentChanges.empty |> replied 1 (Change.Refused "disk full") goneBoard
                  , [ onBoard "s1" "one" (SessionMessages.EndedBefore (Just "disk full")), onBoard "s1" "two" (SessionMessages.EndedBefore (Just "disk full")), otherMessage ]
                  )
                ]
            )
        , describe "a Remove of the session hides its messages too"
            (List.map
                (\( title, after ) ->
                    test title <|
                        \_ ->
                            TestPage.removeStack "page-1" [] { session = "s1", name = "Fix fonts", project = "shop", cards = [], onWork = False } UnsentChanges.empty
                                |> Tuple.first
                                |> after
                                |> TestPage.messages goneBoard
                                |> Expect.equal [ otherMessage ]
                )
                [ ( "while it is pending", identity )
                , ( "once it has landed and the board does not show it", replied 1 (Change.Landed 2) goneBoard )
                ]
            )
        , describe "the reason a Dismiss was refused goes"
            (List.map
                (\( title, between ) ->
                    test title <|
                        \_ ->
                            let
                                later : Snapshot.Snapshot
                                later =
                                    messageBoard 9 [] [ sessionHolding "s1" [ ( "b4", "later" ) ] ]
                            in
                            dismissed UnsentChanges.empty
                                |> replied 1 (Change.Refused "disk full") goneBoard
                                |> between
                                |> UnsentChanges.boardShown later
                                |> TestPage.messages later
                                |> Expect.equal [ onBoard "s1" "later" (SessionMessages.EndedBefore Nothing) ]
                )
                [ ( "on the next try", dismissed >> replied 2 (Change.Landed 5) goneBoard )
                , ( "once the messages are gone", UnsentChanges.boardShown (messageBoard 2 [] []) )
                ]
            )
        , describe "undo passes over messages and Dismisses"
            (List.map
                (\( title, add ) ->
                    test title <|
                        \_ ->
                            let
                                undone : UnsentChanges.Queue -> Maybe (Maybe String)
                                undone =
                                    UnsentChanges.undo "page-1" Nothing (\_ -> { status = Answered, answer = "8080" }) >> Maybe.map Tuple.first

                                picked : UnsentChanges.Queue
                                picked =
                                    TestPage.change "page-1" "c1" (Change.Pick "8080") { status = Snapshot.Open, answer = "" } UnsentChanges.empty
                                        |> Tuple.first
                            in
                            ( undone (add picked), undone (add UnsentChanges.empty) )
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
                                followed : UnsentChanges.Queue
                                followed =
                                    UnsentChanges.follow [ formerlyS1 ] queue
                            in
                            ( UnsentChanges.toSend followed |> Maybe.map sentAs, TestPage.messages emptyBoard followed )
                                |> Expect.equal ( sends, shows )
                )
                [ ( "a pending message goes to it with its change id"
                  , queued [ "one" ]
                  , ( Just ( "page-1:1", Change.Message (toNew "one") ), [ newMessage SessionMessages.MessageUnsent ] )
                  )
                , ( "a refused message moves to it, and is not sent again"
                  , queued [ "one" ] |> replied 1 (Change.Refused "no") emptyBoard
                  , ( Nothing, [ newMessage (SessionMessages.MessageRefused "page-1:1" "no") ] )
                  )
                , ( "a landed message stays"
                  , queued [ "one" ] |> replied 1 (Change.Landed 2) emptyBoard
                  , ( Nothing, [ mine "one" (SessionMessages.EndedBefore Nothing) ] )
                  )
                , ( "a Dismiss stays"
                  , dismissed UnsentChanges.empty
                  , ( Just ( "page-1:1", Change.Dismiss { session = "s1" } ), [] )
                  )
                ]
            )
        , test "a report's restored queue loses its pending message on the owner's next change, and keeps its refusals" <|
            \_ ->
                dismissed UnsentChanges.empty
                    |> sendAlso "refused"
                    |> sendAlso "pending"
                    |> replied 1 (Change.Refused "disk full") goneBoard
                    |> replied 2 (Change.Refused "too long") goneBoard
                    |> UnsentChanges.restored UnsentChanges.empty
                    |> UnsentChanges.discardRestored
                    |> TestPage.messages goneBoard
                    |> Expect.equal
                        [ onBoard "s1" "one" (SessionMessages.EndedBefore (Just "disk full"))
                        , onBoard "s1" "two" (SessionMessages.EndedBefore (Just "disk full"))
                        , otherMessage
                        , mine "refused" (SessionMessages.MessageRefused "page-1:2" "too long")
                        ]
        , test "a report's restored queue keeps why the switch was refused at the owner's next change" <|
            \_ ->
                TestPage.switchScheduler "page-1" True UnsentChanges.empty
                    |> Tuple.first
                    |> replied 1 (Change.Refused "no such name") emptyBoard
                    |> UnsentChanges.restored UnsentChanges.empty
                    |> UnsentChanges.discardRestored
                    |> TestPage.switchRefusal
                    |> Expect.equal (Just "no such name")
        ]


{-| A queue holding a remove of s1, pressed on the Work section or on a stack.
-}
removeQueued : Bool -> UnsentChanges.Queue
removeQueued onWork =
    TestPage.removeStack "page-1" [] { session = "s1", name = "Fix fonts", project = "shop", cards = [], onWork = onWork } UnsentChanges.empty
        |> Tuple.first


removalOfS1 : Bool -> Maybe String -> Bool -> RemovedSessions.RemovedSession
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
mine : String -> SessionMessages.MessageState -> SessionMessages.SessionMessage
mine text state =
    { session = "s1", name = "Fix fonts", project = "shop", text = text, state = state }


newMessage : SessionMessages.MessageState -> SessionMessages.SessionMessage
newMessage state =
    { session = "new", name = "Fix fonts", project = "shop", text = "one", state = state }


{-| A message the snapshot holds, as it shows.
-}
onBoard : String -> String -> SessionMessages.MessageState -> SessionMessages.SessionMessage
onBoard session text state =
    { session = session, name = "", project = "", text = text, state = state }


otherMessage : SessionMessages.SessionMessage
otherMessage =
    onBoard "s2" "other" (SessionMessages.EndedBefore Nothing)


{-| These messages to s1, sent in turn from an empty queue.
-}
queued : List String -> UnsentChanges.Queue
queued texts =
    List.foldl sendAlso UnsentChanges.empty texts


{-| These messages to s1, sent in turn, as a reloaded page reads them back from
storage.
-}
readBack : List String -> UnsentChanges.Queue
readBack texts =
    SavedChanges.writes UnsentChanges.empty (queued texts)
        |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
        |> Encode.list identity
        |> Encode.encode 0
        |> SavedChanges.fromStorage


sendAlso : String -> UnsentChanges.Queue -> UnsentChanges.Queue
sendAlso text =
    TestPage.sendMessage "page-1" (toS1 text) >> Tuple.first


dismissed : UnsentChanges.Queue -> UnsentChanges.Queue
dismissed =
    TestPage.dismissMessages "page-1" "s1" >> Tuple.first


{-| The queue after this reply to the nth change.
-}
replied : Int -> Change.Reply -> Snapshot.Snapshot -> UnsentChanges.Queue -> UnsentChanges.Queue
replied n outcome board queue =
    UnsentChanges.reply ("page-1:" ++ String.fromInt n) outcome board queue
        |> Maybe.map (\( after, _, _ ) -> after)
        |> Maybe.withDefault queue


sentAs : Change.Change -> ( String, Change.Action )
sentAs change =
    ( change.id, change.action )


messageBoard : Int -> List Snapshot.Running -> List Snapshot.Session -> Snapshot.Snapshot
messageBoard seq running sessions =
    { emptyBoard | seq = seq, running = running, sessions = sessions }


{-| s1 and s2, neither running, with messages not picked up.
-}
goneBoard : Snapshot.Snapshot
goneBoard =
    messageBoard 1 [] [ sessionHolding "s1" [ ( "b1", "one" ), ( "b2", "two" ) ], sessionHolding "s2" [ ( "b3", "other" ) ] ]


sessionHolding : String -> List ( String, String ) -> Snapshot.Session
sessionHolding id messages =
    sessionSent id (List.map (\( batch, text ) -> ( batch, text, "" )) messages)


{-| A session holding messages, each with the change id it was sent with.
-}
sessionSent : String -> List ( String, String, String ) -> Snapshot.Session
sessionSent id messages =
    let
        held : Snapshot.Session
        held =
            Fixtures.session []
    in
    { held | session = id, messages = List.map (\( batch, text, change ) -> { batch = batch, text = text, change = change }) messages }


takingAs : String -> Snapshot.Running
takingAs id =
    let
        base : Snapshot.Running
        base =
            Fixtures.running id
    in
    { base | takesMessages = True }


{-| The running session "new", which was s1.
-}
formerlyS1 : Snapshot.Running
formerlyS1 =
    let
        base : Snapshot.Running
        base =
            takingAs "new"
    in
    { base | formerly = [ "s1" ] }
