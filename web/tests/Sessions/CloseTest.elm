module Sessions.CloseTest exposing (suite)

{-| Closing the tab of a session docket started, from its Work line and from no
stack: when the button is offered, what a press posts and shows, and what each
reply leaves; and how the Work line says the session's landing goes.
-}

import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Http
import Json.Encode as Encode
import Kit.RichText as RichText
import Main
import Page.Page as Page
import Sessions.Removing as Removing
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads
import Time


suite : Test
suite =
    describe "closing a session's tab"
        [ offered
        , pressing
        , inPlace
        , accepted
        , refusals
        , reloading
        , workLandings
        , workOffers
        , workClosing
        , workUnsentWindow
        , workRemoving
        ]


offered : Test
offered =
    describe "the Close tab button"
        [ test "is on no stack, though the session has a thread and docket calls it closable" <|
            \_ ->
                loaded [ landedWithC4 ]
                    |> stackOf "s2"
                    |> Expect.all
                        [ Query.has [ Selector.id "card-c4" ]
                        , Query.findAll closeButton >> Query.count (Expect.equal 0)
                        ]
        , test "comes on the Work line once a changes reply says the session is closable" <|
            \_ ->
                loadedOnWork [ notClosable ]
                    |> apply [ TestPage.boardChanged (boardOf 2 [ closableSession ]) ]
                    |> buttons "s2" 1
        , test "goes from the Work line once a changes reply no longer says the session is closable" <|
            \_ ->
                apply [ TestPage.boardChanged (boardOf 2 [ { notClosable | landNote = Just "landed" } ]) ] startOnWork
                    |> buttons "s2" 0
        ]


pressing : Test
pressing =
    describe "a press"
        [ test "posts one close under the page's next change id" <|
            \_ ->
                Main.requestsFor start press
                    |> TestPage.sameRequests [ closeRequest 1 ]
        , test "leaves another closable session's line with its button and no mark" <|
            \_ ->
                apply [ press ] (loadedOnWork [ closableSession, Fixtures.closable "s3" [] ])
                    |> Expect.all [ buttons "s3" 1, unmarked "s3" ]
        , test "marks no card of its stack" <|
            \_ ->
                apply [ press ] (loaded [ Fixtures.closable "s2" [ card "c4" ] ])
                    |> viewing
                    |> Query.find [ Selector.id "card-c4" ]
                    |> Expect.all [ Query.has [ Selector.id "card-c4" ], Query.hasNot [ dataPart "unsent" ] ]
        , test "shows on the session's stack neither that it is not yet sent nor why it was refused" <|
            \_ ->
                loaded [ landedWithC4 ]
                    |> Expect.all
                        [ apply [ press ] >> stackOf "s2" >> Query.findAll [ dataPart "unsent" ] >> Query.count (Expect.equal 0)
                        , apply [ press, refused 1 rexFailure ] >> stackOf "s2" >> Query.findAll [ dataPart "refused" ] >> Query.count (Expect.equal 0)
                        ]
        , test "pressed again while the close is out posts nothing and leaves one change" <|
            \_ ->
                apply [ press ] start
                    |> Expect.all
                        [ \m -> Main.requestsFor m press |> Expect.equal []
                        , apply [ press ]
                            >> viewing
                            >> Query.find [ dataPiece "sync" ]
                            >> Query.has [ Selector.text "Sending 1 change…" ]
                        ]
        , test "a failed attempt keeps the button away and the line marked, and is sent again with its change id" <|
            \_ ->
                apply [ press, failed 1 ] startOnWork
                    |> Expect.all
                        [ closing
                        , \m -> Main.requestsFor m Page.RetryTicked |> TestPage.sameRequests [ closeRequest 1 ]
                        , apply [ Page.RetryTicked ] >> closing
                        ]
        , test "on a page restored from a report drops the unsent close and posts its own" <|
            \_ ->
                let
                    both : Page.Model
                    both =
                        loadedOnWork [ closableSession, Fixtures.closable "s3" [] ]

                    restored : Page.Model
                    restored =
                        Main.init { flags | page = "page-1", report = Just "r1" }
                            |> Tuple.first
                            |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just (apply [ press ] { both | page = "page-0" }) }) ]

                    pressOther : Page.Msg
                    pressOther =
                        Page.RemovingMsg (Removing.ClosePressed "s3")
                in
                restored
                    |> Expect.all
                        [ closing
                        , \m -> Main.requestsFor m pressOther |> TestPage.sameRequests [ Requests.closeRequest "page-1" "page-1:1" "s3" ]
                        , apply [ pressOther ] >> buttons "s2" 1
                        , apply [ pressOther ] >> unmarked "s2"
                        , apply [ pressOther ] >> buttons "s3" 0
                        ]
        ]


inPlace : Test
inPlace =
    describe "the land label, above the card c4 the owner types in"
        (List.map
            (\( name, ( before, after ), ( shownBefore, shownAfter ) ) ->
                test name <|
                    \_ ->
                        let
                            typing : Page.Model
                            typing =
                                apply [ Page.ThreadsMsg (Threads.FieldFocused "c4") ] (loaded [ before ])
                        in
                        ( typing, apply [ TestPage.boardChanged (boardOf 2 [ after ]) ] typing )
                            |> Expect.all
                                [ Tuple.first >> startedStackParts shownBefore
                                , Tuple.second >> startedStackParts shownAfter
                                ]
            )
            [ ( "going adds and removes no part of the stack", ( landedWithC4, notLandedWithC4 ), ( 1, 0 ) )
            , ( "coming adds and removes no part of the stack", ( notLandedWithC4, landedWithC4 ), ( 0, 1 ) )
            ]
        )


{-| s2's stack with c4, its heading lines inside the one "started" part, showing
this many land labels.
-}
startedStackParts : Int -> Page.Model -> Expectation
startedStackParts shown =
    stackOf "s2"
        >> Expect.all
            [ Query.findAll [ dataPart "landing" ] >> Query.count (Expect.equal shown)
            , Query.has [ Selector.id "card-c4" ]
            , TestQuery.childrenAre
                [ TestQuery.Holds (Selector.class "shead")
                , TestQuery.Holds (dataPart "started")
                , TestQuery.Empty
                , TestQuery.Empty
                , TestQuery.Empty
                , TestQuery.Holds (dataPart "source")
                , TestQuery.Holds (dataPiece "send")
                , TestQuery.Holds (dataPart "remove")
                ]
            ]


accepted : Test
accepted =
    describe "an accepted close"
        [ describe "keeps the button away with no mark and no refusal"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply ([ press, landed 1 5 ] ++ msgs) startOnWork
                                |> Expect.all [ buttons "s2" 0, unmarked "s2", unrefused "s2" ]
                )
                [ ( "before the board that carries it arrives", [] )
                , ( "over a board older than it", [ TestPage.boardChanged (boardOf 3 [ closableSession ]) ] )
                , ( "once the board carries it", [ TestPage.boardChanged (boardOf 5 [ { notClosable | landNote = Just "landed" } ]) ] )
                ]
            )
        , test "a press before the board carries it posts nothing" <|
            \_ ->
                Main.requestsFor (apply [ press, landed 1 5 ] start) press
                    |> Expect.equal []
        , test "u does not take it back before the board carries it" <|
            \_ ->
                Main.requestsFor (apply [ press, landed 1 5 ] start) (Page.ThreadsMsg Threads.UndoKeyed)
                    |> Expect.equal []
        , describe "a reply moves no focus out of the field the owner types in"
            (List.map
                (\( name, reply ) ->
                    test name <|
                        \_ ->
                            apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), press, reply ] (loaded [ Fixtures.session [ card "c1" ], closableSession ])
                                |> Expect.all
                                    [ TestPage.focusedThread >> Expect.equal (Just "c1")
                                    , .threads >> .typing >> Expect.equal (Just "c1")
                                    ]
                )
                [ ( "when the close is accepted", landed 1 2 )
                , ( "when the close is refused", refused 1 rexFailure )
                ]
            )
        ]


refusals : Test
refusals =
    describe "a refused close"
        [ test "says why on its Work line, which still shows landed and offers the button again" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] startOnWork
                    |> refusedOnLine
        , test "leaves no page notice and nothing to send" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] start
                    |> Expect.all
                        [ .notice >> Expect.equal Nothing
                        , viewing >> Query.findAll [ dataPiece "sync" ] >> Query.count (Expect.equal 0)
                        ]
        , test "shows on no other session's line" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] (loadedOnWork [ closableSession, Fixtures.closable "s3" [] ])
                    |> unrefused "s3"
        , test "goes at the next press, which posts a new close" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] startOnWork
                    |> Expect.all
                        [ \m -> Main.requestsFor m press |> TestPage.sameRequests [ closeRequest 2 ]
                        , apply [ press ] >> closing
                        , apply [ press ] >> unrefused "s2"
                        ]
        , test "stands on the Work line beside the stack's send refusal, and the next press drops only its own" <|
            \_ ->
                let
                    both : Page.Model
                    both =
                        apply [ Page.ThreadsMsg (Threads.SendPressed "s2"), refused 1 "nothing to send", press, refused 2 rexFailure ]
                            (loaded [ Fixtures.closable "s2" [ answered "c4" ] ])

                    onItsLine : Page.Model -> Page.Model
                    onItsLine =
                        apply [ Page.TabOpened "work" ]
                in
                both
                    |> Expect.all
                        [ refusalLine "Not sent: nothing to send" 1
                        , onItsLine >> lineRefusal ("Not applied: " ++ rexFailure) 1
                        , apply [ press ] >> refusalLine "Not sent: nothing to send" 1
                        , apply [ press ] >> onItsLine >> lineRefusal ("Not applied: " ++ rexFailure) 0
                        ]
        ]


reloading : Test
reloading =
    describe "a close kept across a reload"
        [ test "is posted again under its change id, from the new page" <|
            \_ ->
                Main.requestsFor (reloaded [ press, failed 1 ]) Page.Started
                    |> TestPage.sameRequests
                        [ Requests.closeRequest "page-2" "page-1:1" "s2"
                        , Requests.boardRequest "page-2" 0 Nothing
                        , Requests.backlogRequest "page-2"
                        ]
        , test "shows no button and marks the line on the board the new page gets" <|
            \_ ->
                reloaded [ press ]
                    |> apply [ TestPage.boardLoaded (boardOf 1 [ closableSession ]), Page.TabOpened "work" ]
                    |> closing
        , describe "and then refused says why on its line, with no page notice"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            reloaded [ press ]
                                |> apply (msgs ++ [ Page.TabOpened "work" ])
                                |> Expect.all [ refusedOnLine, .notice >> Expect.equal Nothing ]
                )
                [ ( "when the reply follows the board", [ TestPage.boardLoaded (boardOf 1 [ closableSession ]), refused 1 rexFailure ] )
                , ( "when the reply comes before the board", [ refused 1 rexFailure, TestPage.boardLoaded (boardOf 1 [ closableSession ]) ] )
                ]
            )
        ]



-- THE PAGE


rexFailure : String
rexFailure =
    "rex could not close the tab: Error: no server"


closableSession : Snapshot.Session
closableSession =
    Fixtures.closable "s2" []


notClosable : Snapshot.Session
notClosable =
    { closableSession | closable = False }


landedWithC4 : Snapshot.Session
landedWithC4 =
    Fixtures.closable "s2" [ card "c4" ]


notLandedWithC4 : Snapshot.Session
notLandedWithC4 =
    { landedWithC4 | landNote = Nothing, closable = False }


card : String -> Snapshot.Card
card cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId }


answered : String -> Snapshot.Card
answered cardId =
    let
        base : Snapshot.Card
        base =
            card cardId
    in
    { base | status = Snapshot.Answered, answer = "8080" }


cardWith : Snapshot.Status -> String -> Snapshot.Card
cardWith status cardId =
    let
        base : Snapshot.Card
        base =
            card cardId
    in
    { base | status = status }


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }


loaded : List Snapshot.Session -> Page.Model
loaded sessions =
    apply [ TestPage.boardLoaded (boardOf 1 sessions) ] TestPage.fresh


start : Page.Model
start =
    loaded [ closableSession ]


loadedOnWork : List Snapshot.Session -> Page.Model
loadedOnWork sessions =
    apply [ Page.TabOpened "work" ] (loaded sessions)


{-| `start` on its Work section.
-}
startOnWork : Page.Model
startOnWork =
    loadedOnWork [ closableSession ]


{-| A page loaded anew, finding what these messages on `start` left in storage.
-}
reloaded : List Page.Msg -> Page.Model
reloaded msgs =
    let
        stored : List Encode.Value
        stored =
            List.foldl
                (\msg ( model, held ) ->
                    ( apply [ msg ] model, List.foldl TestPage.storageWrite held (Main.unsentWritesFor model msg) )
                )
                ( start, [] )
                msgs
                |> Tuple.second
    in
    Main.init { flags | page = "page-2", unsent = Just (Encode.encode 0 (Encode.list identity stored)) }
        |> Tuple.first


press : Page.Msg
press =
    Page.RemovingMsg (Removing.ClosePressed "s2")


closeRequest : Int -> Requests.Request
closeRequest n =
    Requests.closeRequest "page-1" ("page-1:" ++ String.fromInt n) "s2"


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded ("page-1:" ++ String.fromInt n) seq


failed : Int -> Page.Msg
failed n =
    TestPage.replyFailed ("page-1:" ++ String.fromInt n)


{-| Docket's 409 to the change with this number; a reloaded page's stored change
keeps the number the first page gave it.
-}
refused : Int -> String -> Page.Msg
refused n why =
    TestPage.changeReplied ("page-1:" ++ String.fromInt n)
        (Requests.changeResult
            (Http.BadStatus_ { url = "", statusCode = 409, statusText = "", headers = Dict.empty }
                (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))
            )
        )



-- THE WORK SECTION


{-| Docket started session s1 "Fix fonts" in "/w/shop", which runs and has no
threads; the owner is on the Work section.
-}
workLandings : Test
workLandings =
    describe "the Work line of a session docket started says how its landing goes"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        onWork [ { fontsRunning | status = row.running } ] [ row.session ]
                            |> Expect.all
                                [ workLine
                                    >> Query.find [ Selector.class "session-line" ]
                                    >> TestQuery.childrenAre
                                        [ TestQuery.Holds (dataPart "label")
                                        , TestQuery.Holds (dataPart "status")
                                        , TestQuery.Holds (dataPart "landing")
                                        ]
                                , lineReads "label" "Fix fonts"
                                , lineReads "status" row.status
                                , lineReads "landing" row.note
                                , underButtons row.buttons
                                ]
            )
            [ { name = "busy and told to land: landing, with Remove"
              , running = "busy"
              , session = { landedFonts | landing = True, landNote = Nothing, closable = False }
              , status = "busy"
              , note = "landing"
              , buttons = [ "Remove" ]
              }
            , { name = "asked for its hand-off: the note in the place of landing, with Remove"
              , running = "idle"
              , session = { landedFonts | landing = True, landNote = Just "waiting for hand-off", closable = False }
              , status = "idle"
              , note = "waiting for hand-off"
              , buttons = [ "Remove" ]
              }
            , { name = "landed with its tab left open: landed, with Close tab before Remove"
              , running = "idle"
              , session = landedFonts
              , status = "idle"
              , note = "landed"
              , buttons = [ "Close tab", "Remove" ]
              }
            , { name = "landed and rex could not close its tab: why, with Close tab before Remove"
              , running = "idle"
              , session = { landedFonts | landNote = Just "rex could not close the tab: no server running" }
              , status = "idle"
              , note = "rex could not close the tab: no server running"
              , buttons = [ "Close tab", "Remove" ]
              }
            , { name = "idle after a failed restart: why beside since when it is idle, with Remove"
              , running = "idle"
              , session = restartFailed
              , status = "idle since 10:42"
              , note = "restart failed: rex could not open the tab: no such folder"
              , buttons = [ "Remove" ]
              }
            ]
            ++ [ test "after a failed restart its two messages stand above Remove" <|
                    \_ ->
                        onWork [ fontsRunning ] [ restartFailed ]
                            |> workAbout
                            |> TestQuery.childrenAre
                                [ TestQuery.Empty
                                , TestQuery.Holds (Selector.class "last-messages")
                                , TestQuery.Empty
                                , TestQuery.Empty
                                , TestQuery.Empty
                                , TestQuery.Holds (dataPart "remove")
                                ]
               , test "a session whose process is gone keeps a line under its folder's project, with its note, no status, Close tab and Remove" <|
                    \_ ->
                        onWork [] [ landedFonts ]
                            |> Expect.all
                                [ viewing >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ Selector.exactText "shop" ]
                                , lineReads "label" "Fix fonts"
                                , lineReads "landing" "landed"
                                , workLine >> Query.hasNot [ dataPart "status" ]
                                , underButtons [ "Close tab", "Remove" ]
                                ]
               , test "a session with lines in two projects shows its note and buttons on both" <|
                    \_ ->
                        apply
                            [ TestPage.boardLoaded (workBoard 1 [ fontsRunning ] [ Fixtures.unitIn "docket" "s1" "dk-1", Fixtures.unitIn "shop" "s1" "dk-2" ] [ landedFonts ])
                            , Page.TabOpened "work"
                            ]
                            TestPage.fresh
                            |> viewing
                            |> Query.findAll [ dataPiece "work-session" ]
                            |> Expect.all
                                (Query.count (Expect.equal 2)
                                    :: List.map
                                        (\index ->
                                            Query.index index
                                                >> Expect.all
                                                    [ Query.find [ dataPart "landing" ] >> Query.has [ Selector.exactText "landed" ]
                                                    , Query.find [ dataPart "about" ] >> Query.find [ dataPart "close" ] >> Query.has [ Selector.exactText "Close tab" ]
                                                    , Query.find [ dataPart "about" ] >> Query.has [ dataPart "remove" ]
                                                    ]
                                        )
                                        [ 0, 1 ]
                                )
               , test "a landing note marks no project header and adds nothing to the Work tab's name" <|
                    \_ ->
                        onWork [ fontsRunning ] [ landedFonts ]
                            |> Expect.all
                                [ lineReads "landing" "landed"
                                , viewing >> Query.find [ dataPart "header" ] >> Query.has [ Selector.attribute (Html.Attributes.attribute "data-blocked" "false") ]
                                , viewing >> Query.find [ dataPiece "tabs" ] >> Query.find [ Selector.attribute (Html.Attributes.href "/work") ] >> Query.has [ Selector.exactText "Work" ]
                                ]
               ]
        )


workOffers : Test
workOffers =
    describe "what stands under a Work line"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        onWork row.running [ row.session ]
                            |> Expect.all
                                [ underButtons row.buttons
                                , viewing >> Query.findAll [ dataPart "landing" ] >> Query.count (Expect.equal row.notes)
                                ]
            )
            [ { name = "Remove for a landing note while the session waits in its terminal"
              , running = [ { fontsRunning | status = "waiting", waitingFor = "permission prompt" } ]
              , session = { landedFonts | closable = False }
              , buttons = [ "Remove" ]
              , notes = 1
              }
            , { name = "Close tab and Remove, with no note, for one that landed, ended and can still be closed"
              , running = []
              , session = { landedFonts | ended = True, landNote = Nothing }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 0
              }
            , { name = "Close tab and Remove for a replaced session docket calls closable"
              , running = []
              , session = { landedFonts | landNote = Nothing, replacedBy = Just "s2" }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 0
              }
            , { name = "nothing for a session that is not idle, has no note and cannot be closed"
              , running = [ fontsRunning ]
              , session = { landedFonts | landNote = Nothing, closable = False }
              , buttons = []
              , notes = 0
              }
            , { name = "the note alone for a session with an open thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | closable = False, cards = [ card "c4" ] }
              , buttons = []
              , notes = 1
              }
            , { name = "the note and Remove for a session with a sent thread that is marked idle"
              , running = [ fontsRunning ]
              , session = { restartFailed | cards = [ cardWith Snapshot.Sent "c4" ] }
              , buttons = [ "Remove" ]
              , notes = 1
              }
            , { name = "Close tab and Remove for a landed session with a sent thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | cards = [ cardWith Snapshot.Sent "c4" ] }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 1
              }
            , { name = "Close tab and Remove for a landed session with a withdrawn thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | cards = [ cardWith Snapshot.Withdrawn "c4" ] }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 1
              }
            , { name = "the note alone for a session with a parked thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | closable = False, cards = [ cardWith Snapshot.Later "c4" ] }
              , buttons = []
              , notes = 1
              }
            , { name = "the note alone for a session with an answered thread not yet sent"
              , running = [ fontsRunning ]
              , session = { landedFonts | closable = False, cards = [ cardWith Snapshot.Answered "c4" ] }
              , buttons = []
              , notes = 1
              }
            , { name = "no note, Close tab or Remove on a running line for what docket holds for its former id"
              , running = [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ]
              , session = landedFonts
              , buttons = []
              , notes = 0
              }
            ]
            ++ [ test "what docket holds for a former id of a running session gets no line of its own" <|
                    \_ ->
                        onWork [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ] [ landedFonts ]
                            |> viewing
                            |> Query.findAll [ dataPiece "work-session" ]
                            |> Query.count (Expect.equal 1)
               , describe "an open thread under a running session's former id takes no Remove off its line"
                    (List.map
                        (\row ->
                            test row.name <|
                                \_ ->
                                    onWork [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ]
                                        [ { landedFonts | landNote = Nothing, closable = False, cards = [ card "c4" ] }
                                        , row.session
                                        ]
                                        |> underButtons row.buttons
                        )
                        [ { name = "when the session has landed: Close tab and Remove"
                          , session = { landedFonts | session = "s2" }
                          , buttons = [ "Close tab", "Remove" ]
                          }
                        , { name = "when the session is landing: Remove"
                          , session = { landedFonts | session = "s2", landing = True, landNote = Nothing, closable = False }
                          , buttons = [ "Remove" ]
                          }
                        ]
                    )
               ]
        )


workClosing : Test
workClosing =
    describe "Close tab on a Work line"
        [ test "a press sends ClosePressed for the session" <|
            \_ ->
                onWork [ fontsRunning ] [ landedFonts ]
                    |> workAbout
                    |> Query.find closeButton
                    |> Event.simulate Event.click
                    |> Event.expect (Page.RemovingMsg (Removing.ClosePressed "s1"))
        , test "after the press Not sent yet stands in the button's place, before Remove" <|
            \_ ->
                onWork [ fontsRunning ] [ landedFonts ]
                    |> apply [ Page.RemovingMsg (Removing.ClosePressed "s1") ]
                    |> Expect.all
                        [ underButtons [ "Remove" ]
                        , workAbout
                            >> TestQuery.childrenAre
                                [ TestQuery.Empty
                                , TestQuery.Empty
                                , TestQuery.Empty
                                , TestQuery.Holds (dataPart "unsent")
                                , TestQuery.Empty
                                , TestQuery.Holds (dataPart "remove")
                                ]
                        , workAbout >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        ]
        , test "a refused close says why between the button, which is back, and Remove, also after a new board" <|
            \_ ->
                onWork [ fontsRunning ] [ landedFonts ]
                    |> apply
                        [ Page.RemovingMsg (Removing.ClosePressed "s1")
                        , refused 1 "rex could not close the tab: no server running"
                        , TestPage.boardLoaded (workBoard 2 [ fontsRunning ] [] [ landedFonts ])
                        ]
                    |> Expect.all
                        [ underButtons [ "Close tab", "Remove" ]
                        , workAbout
                            >> TestQuery.childrenAre
                                [ TestQuery.Empty
                                , TestQuery.Empty
                                , TestQuery.Holds (dataPart "close")
                                , TestQuery.Empty
                                , TestQuery.Holds (dataPart "refused")
                                , TestQuery.Holds (dataPart "remove")
                                ]
                        , workAbout >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText "Not applied: rex could not close the tab: no server running" ]
                        , workLine >> Query.hasNot [ dataPart "unsent" ]
                        ]
        ]


{-| The line of s1, which no process holds, with its close not yet taken when a
snapshot arrives on which s1 has no note and cannot be closed, as when docket
has closed the tab and the reply is lost.
-}
workUnsentWindow : Test
workUnsentWindow =
    let
        closedUnheard : Page.Msg
        closedUnheard =
            TestPage.boardLoaded (workBoard 2 [] [] [ { landedFonts | closable = False, landNote = Nothing } ])

        pressed : Page.Model
        pressed =
            onWork [] [ landedFonts ]
                |> apply [ Page.RemovingMsg (Removing.ClosePressed "s1") ]
    in
    describe "a line no process holds, while its close is not yet taken"
        [ test "stands with Not sent yet and Remove over a board that no longer has its tab to close" <|
            \_ ->
                pressed
                    |> apply [ closedUnheard ]
                    |> Expect.all
                        [ lineReads "label" "Fix fonts"
                        , workAbout >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        , underButtons [ "Remove" ]
                        ]
        , test "keeps the question about removing it over that board" <|
            \_ ->
                pressed
                    |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1"), closedUnheard ]
                    |> workAbout
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Fix fonts from the docket?" ]
        , test "takes the question with it when it goes, so the session is not asked about when it is back and idle" <|
            \_ ->
                let
                    tabClosed : Int -> Page.Msg
                    tabClosed seq =
                        TestPage.boardLoaded (workBoard seq [] [] [ { landedFonts | closable = False, landNote = Nothing } ])
                in
                pressed
                    |> apply
                        [ Page.RemovingMsg (Removing.RemovePressed "s1")
                        , tabClosed 2
                        , landed 1 3
                        , tabClosed 3
                        , TestPage.boardLoaded (workBoard 4 [ fontsRunning ] [] [ { restartFailed | landNote = Nothing } ])
                        ]
                    |> Expect.all
                        [ underButtons [ "Remove" ]
                        , workAbout >> Query.hasNot [ dataPart "remove-question" ]
                        ]
        ]


workRemoving : Test
workRemoving =
    describe "from Yes to removing it the line has Removed in place of its note, what a close left, its messages and its mark"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        onWork [ fontsRunning ] [ { restartFailed | closable = True } ]
                            |> apply (row.before ++ [ Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ] ++ row.after)
                            |> Expect.all
                                [ workAbout >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts", Selector.exactText row.says ]
                                , underButtons []
                                , workLine >> Query.hasNot [ dataPart "landing" ]
                                , workAbout >> Query.hasNot [ dataPart "last-prompt" ]
                                , workAbout >> Query.hasNot [ Selector.exactText "Not applied: no server" ]
                                , workAbout >> Query.findAll [ dataPart "unsent" ] >> Query.count (Expect.equal row.unsent)
                                , workLine >> Query.find [ dataPart "status" ] >> Query.has [ Selector.exactText "idle" ]
                                , workLine >> Query.hasNot [ Selector.attribute (Html.Attributes.attribute "data-marked" "true") ]
                                ]
            )
            [ { name = "while a close is not yet taken", before = [ Page.RemovingMsg (Removing.ClosePressed "s1") ], after = [], says = "Not sent yet", unsent = 1 }
            , { name = "after a refused close", before = [ Page.RemovingMsg (Removing.ClosePressed "s1"), refused 1 "no server" ], after = [], says = "Not sent yet", unsent = 1 }
            , { name = "and they do not come back when docket refuses the remove"
              , before = [ Page.RemovingMsg (Removing.ClosePressed "s1"), refused 1 "no server" ]
              , after = [ TestPage.replyRefused "page-1:2" "disk full", TestPage.boardLoaded (workBoard 2 [ fontsRunning ] [] [ { restartFailed | closable = True } ]) ]
              , says = "Not sent: disk full"
              , unsent = 0
              }
            ]
            ++ [ test "nor does the note of the id the removed session goes on under through /clear show" <|
                    \_ ->
                        onWork [ fontsRunning ] [ landedFonts ]
                            |> apply
                                [ Page.RemovingMsg (Removing.RemovePressed "s1")
                                , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                                , TestPage.boardLoaded (workBoard 2 [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ] [] [ { landedFonts | session = "s2" } ])
                                ]
                            |> Expect.all
                                [ workAbout >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts" ]
                                , workLine >> Query.hasNot [ dataPart "landing" ]
                                ]
               , test "once docket refuses the remove, the id it goes on under shows its note, Close tab and Remove beside the refusal" <|
                    \_ ->
                        onWork [ fontsRunning ] [ landedFonts ]
                            |> apply
                                [ Page.RemovingMsg (Removing.RemovePressed "s1")
                                , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                                , TestPage.replyRefused "page-1:1" "unknown session s1"
                                , TestPage.boardLoaded (workBoard 2 [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ] [] [ { landedFonts | session = "s2" } ])
                                ]
                            |> Expect.all
                                [ workAbout >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts", Selector.exactText "Not sent: unknown session s1" ]
                                , lineReads "landing" "landed"
                                , underButtons [ "Close tab", "Remove" ]
                                , workAbout
                                    >> TestQuery.childrenAre
                                        [ TestQuery.Holds (dataPart "removed")
                                        , TestQuery.Empty
                                        , TestQuery.Holds (dataPart "close")
                                        , TestQuery.Empty
                                        , TestQuery.Empty
                                        , TestQuery.Holds (dataPart "remove")
                                        ]
                                ]
               ]
        )


fontsRunning : Snapshot.Running
fontsRunning =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop" }


{-| s1 "Fix fonts", landed, with its tab left open.
-}
landedFonts : Snapshot.Session
landedFonts =
    let
        base : Snapshot.Session
        base =
            Fixtures.closable "s1" []
    in
    { base | project = "/w/shop", name = Just "Fix fonts" }


{-| s1 idle since 10:42 UTC on the day of the page's last reply, its restart
failed.
-}
restartFailed : Snapshot.Session
restartFailed =
    { landedFonts
        | landNote = Just "restart failed: rex could not open the tab: no such folder"
        , closable = False
        , idleSince = Just (Time.millisToPosix 1798195320000)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done." ] ]
    }


workBoard : Int -> List Snapshot.Running -> List Snapshot.Unit -> List Snapshot.Session -> Snapshot.Snapshot
workBoard seq running units sessions =
    { emptyBoard | seq = seq, running = running, units = units, sessions = sessions }


onWork : List Snapshot.Running -> List Snapshot.Session -> Page.Model
onWork running sessions =
    apply
        [ TestPage.boardLoaded (workBoard 1 running [] sessions)
        , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000))
        , Page.TabOpened "work"
        ]
        TestPage.fresh


workLine : Page.Model -> Query.Single Page.Msg
workLine =
    viewing >> Query.find [ dataPiece "work-session" ]


workAbout : Page.Model -> Query.Single Page.Msg
workAbout =
    workLine >> Query.find [ dataPart "about" ]


lineReads : String -> String -> Page.Model -> Expectation
lineReads part words =
    workLine >> Query.find [ dataPart part ] >> Query.has [ Selector.exactText words ]


{-| The buttons under the line, in order.
-}
underButtons : List String -> Page.Model -> Expectation
underButtons want =
    workAbout
        >> Query.findAll [ Selector.tag "button" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\index words -> Query.index index >> Query.has [ Selector.exactText words ]) want
            )



-- THE VIEW


stackOf : String -> Page.Model -> Query.Single Page.Msg
stackOf session =
    viewing >> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]


{-| The Work line of the session with that id, which names it when it has no name.
-}
lineOf : String -> Page.Model -> Query.Single Page.Msg
lineOf session =
    viewing >> Query.find [ dataPiece "work-session", Selector.containing [ dataPart "label", Selector.exactText session ] ]


closeButton : List Selector
closeButton =
    [ Selector.tag "button", Selector.containing [ Selector.exactText "Close tab" ] ]


buttons : String -> Int -> Page.Model -> Expectation
buttons session want =
    lineOf session >> Query.findAll closeButton >> Query.count (Expect.equal want)


unmarked : String -> Page.Model -> Expectation
unmarked session =
    lineOf session >> Query.hasNot [ dataPart "unsent" ]


unrefused : String -> Page.Model -> Expectation
unrefused session =
    lineOf session >> Expect.all [ Query.has [ Selector.exactText session ], Query.hasNot [ dataPart "refused" ] ]


{-| s2 with its close not yet confirmed: no button, and the line marked.
-}
closing : Page.Model -> Expectation
closing =
    Expect.all
        [ buttons "s2" 0
        , lineOf "s2" >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
        ]


{-| s2 after its close was refused for rex: the reason, still landed, the button
back and no mark.
-}
refusedOnLine : Page.Model -> Expectation
refusedOnLine =
    Expect.all
        [ lineOf "s2" >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText ("Not applied: " ++ rexFailure) ]
        , lineOf "s2" >> Query.find [ dataPart "landing" ] >> Query.has [ Selector.exactText "landed" ]
        , buttons "s2" 1
        , unmarked "s2"
        ]


refusalLine : String -> Int -> Page.Model -> Expectation
refusalLine line want =
    stackOf "s2"
        >> Query.findAll [ dataPart "refused", Selector.containing [ Selector.exactText line ] ]
        >> Query.count (Expect.equal want)


lineRefusal : String -> Int -> Page.Model -> Expectation
lineRefusal line want =
    lineOf "s2"
        >> Query.findAll [ dataPart "refused", Selector.containing [ Selector.exactText line ] ]
        >> Query.count (Expect.equal want)
