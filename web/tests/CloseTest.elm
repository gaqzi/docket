module CloseTest exposing (suite)

{-| Closing the tab of a session docket started, from its stack and from its Work
line: when the button is offered, what a press posts and shows, and what each
reply leaves; and how the Work line says the session's landing goes.
-}

import Api
import Board
import Dict
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Http
import Json.Encode as Encode
import Main
import RichText
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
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
        [ describe "is on the stack of a closable session only"
            (List.map
                (\( name, session, want ) ->
                    test name <|
                        \_ ->
                            loaded [ session ]
                                |> buttons "s2" want
                )
                [ ( "once on a closable session with no card", closableSession, 1 )
                , ( "once on a closable session that ended by itself", { closableSession | ended = True, landNote = Nothing }, 1 )
                , ( "not on a landed session with an outstanding card, which docket does not call closable", outstanding, 0 )
                , ( "not on a session docket started that is not closable", notClosable, 0 )
                , ( "not on a session docket did not start", { notClosable | cards = [ card "c4" ], firstPrompt = Nothing, landNote = Nothing }, 0 )
                ]
            )
        , test "stands beside \"replaced by\" on a replaced session docket calls closable" <|
            \_ ->
                loaded [ { closableSession | landNote = Nothing, replacedBy = Just "s3" } ]
                    |> Expect.all
                        [ stackOf "s2" >> Query.has [ Selector.exactText "replaced by s3" ]
                        , buttons "s2" 1
                        ]
        , test "pressing it produces ClosePressed with its session" <|
            \_ ->
                start
                    |> stackOf "s2"
                    |> Query.find closeButton
                    |> Event.simulate Event.click
                    |> Event.expect (Main.ClosePressed "s2")
        , describe "comes once a changes reply says the session is closable again"
            (List.map
                (\( name, status ) ->
                    test name <|
                        \_ ->
                            loaded [ outstanding ]
                                |> apply [ Main.BoardChanged Nothing (boardOf 2 [ { closableSession | cards = [ cardWith status "c4" ] } ]) ]
                                |> buttons "s2" 1
                )
                [ ( "with its outstanding card sent", Board.Sent )
                , ( "with its outstanding card withdrawn", Board.Withdrawn )
                ]
            )
        , test "goes once a changes reply no longer says the session is closable" <|
            \_ ->
                apply [ Main.BoardChanged Nothing (boardOf 2 [ notClosable ]) ] start
                    |> buttons "s2" 0
        ]


pressing : Test
pressing =
    describe "a press"
        [ test "posts one close under the page's next change id" <|
            \_ ->
                Main.requestsFor start press
                    |> Fixtures.sameRequests [ closeRequest 1 ]
        , test "takes the button away and marks the stack before any reply" <|
            \_ ->
                apply [ press ] start
                    |> closing
        , test "leaves another closable stack with its button and no mark" <|
            \_ ->
                apply [ press ] (loaded [ closableSession, Fixtures.closable "s3" [] ])
                    |> Expect.all [ buttons "s3" 1, unmarked "s3" ]
        , test "marks no card of its stack" <|
            \_ ->
                apply [ press ] (loaded [ Fixtures.closable "s2" [ card "c4" ] ])
                    |> view
                    |> Query.find [ Selector.id "card-c4" ]
                    |> Expect.all [ Query.has [ Selector.id "card-c4" ], Query.hasNot [ dataPart "unsent" ] ]
        , test "pressed again while the close is out posts nothing and leaves one change" <|
            \_ ->
                apply [ press ] start
                    |> Expect.all
                        [ \m -> Main.requestsFor m press |> Expect.equal []
                        , apply [ press ]
                            >> view
                            >> Query.find [ dataPiece "sync" ]
                            >> Query.has [ Selector.text "Sending 1 change…" ]
                        ]
        , test "a failed attempt keeps the button away and the stack marked, and is sent again with its change id" <|
            \_ ->
                apply [ press, failed 1 ] start
                    |> Expect.all
                        [ closing
                        , \m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ closeRequest 1 ]
                        , apply [ Main.RetryTicked ] >> closing
                        ]
        , test "on a page restored from a report drops the unsent close and posts its own" <|
            \_ ->
                let
                    both : Main.Model
                    both =
                        loaded [ closableSession, Fixtures.closable "s3" [] ]

                    restored : Main.Model
                    restored =
                        Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                            |> Tuple.first
                            |> apply [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just (apply [ press ] { both | page = "page-0" }) }) ]

                    pressOther : Main.Msg
                    pressOther =
                        Main.ClosePressed "s3"
                in
                restored
                    |> Expect.all
                        [ closing
                        , \m -> Main.requestsFor m pressOther |> Fixtures.sameRequests [ Api.closeRequest "page-1" "page-1:1" "s3" ]
                        , apply [ pressOther ] >> buttons "s2" 1
                        , apply [ pressOther ] >> unmarked "s2"
                        , apply [ pressOther ] >> buttons "s3" 0
                        ]
        ]


inPlace : Test
inPlace =
    describe "the land label and the button, above the card c4 the owner types in"
        (List.map
            (\( name, ( before, after ), ( shownBefore, shownAfter ) ) ->
                test name <|
                    \_ ->
                        let
                            typing : Main.Model
                            typing =
                                apply [ Main.FieldFocused "c4" ] (loaded [ before ])
                        in
                        ( typing, apply [ Main.BoardChanged Nothing (boardOf 2 [ after ]) ] typing )
                            |> Expect.all
                                [ Tuple.first >> startedStackParts shownBefore
                                , Tuple.second >> startedStackParts shownAfter
                                ]
            )
            [ ( "going at once add and remove no part of the stack", ( landedWithC4, notLandedWithC4 ), ( 1, 0 ) )
            , ( "coming at once add and remove no part of the stack", ( notLandedWithC4, landedWithC4 ), ( 0, 1 ) )
            ]
        )


{-| s2's stack with c4, its heading lines inside the one "started" part, showing
this many land labels and Close tab buttons.
-}
startedStackParts : Int -> Main.Model -> Expectation
startedStackParts shown =
    stackOf "s2"
        >> Expect.all
            [ Query.findAll [ dataPart "landing" ] >> Query.count (Expect.equal shown)
            , Query.findAll closeButton >> Query.count (Expect.equal shown)
            , Query.has [ Selector.id "card-c4" ]
            , Fixtures.childrenAre
                [ Fixtures.Holds (Selector.class "shead")
                , Fixtures.Holds (dataPart "started")
                , Fixtures.Empty
                , Fixtures.Empty
                , Fixtures.Holds (dataPart "source")
                , Fixtures.Holds (dataPiece "send")
                , Fixtures.Holds (dataPart "remove")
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
                            apply ([ press, landed 1 5 ] ++ msgs) start
                                |> Expect.all [ buttons "s2" 0, unmarked "s2", unrefused "s2" ]
                )
                [ ( "before the board that carries it arrives", [] )
                , ( "over a board older than it", [ Main.BoardChanged Nothing (boardOf 3 [ closableSession ]) ] )
                , ( "once the board carries it", [ Main.BoardChanged Nothing (boardOf 5 [ notClosable ]) ] )
                ]
            )
        , test "a press before the board carries it posts nothing" <|
            \_ ->
                Main.requestsFor (apply [ press, landed 1 5 ] start) press
                    |> Expect.equal []
        , test "u does not take it back before the board carries it" <|
            \_ ->
                Main.requestsFor (apply [ press, landed 1 5 ] start) Main.UndoKeyed
                    |> Expect.equal []
        , describe "a reply moves no focus out of the field the owner types in"
            (List.map
                (\( name, reply ) ->
                    test name <|
                        \_ ->
                            apply [ Main.FieldFocused "c1", press, reply ] (loaded [ Fixtures.session [ card "c1" ], closableSession ])
                                |> Expect.all
                                    [ .focused >> Expect.equal (Just "c1")
                                    , .typing >> Expect.equal (Just "c1")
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
        [ describe "says why on its stack, which still shows landed and offers the button again"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply ([ press, refused 1 rexFailure ] ++ msgs) start
                                |> refusedOnStack
                )
                [ ( "at the reply", [] )
                , ( "after a changes reply", [ Main.BoardChanged Nothing (boardOf 2 [ closableSession ]) ] )
                , ( "after a whole board", [ Main.BoardLoaded Nothing (Ok (boardOf 2 [ closableSession ])) ] )
                ]
            )
        , test "leaves no page notice and nothing to send" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] start
                    |> Expect.all
                        [ .notice >> Expect.equal Nothing
                        , view >> Query.findAll [ dataPiece "sync" ] >> Query.count (Expect.equal 0)
                        ]
        , test "shows on no other stack" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] (loaded [ closableSession, Fixtures.closable "s3" [] ])
                    |> unrefused "s3"
        , test "goes at the next press, which posts a new close" <|
            \_ ->
                apply [ press, refused 1 rexFailure ] start
                    |> Expect.all
                        [ \m -> Main.requestsFor m press |> Fixtures.sameRequests [ closeRequest 2 ]
                        , apply [ press ] >> closing
                        , apply [ press ] >> unrefused "s2"
                        ]
        , test "stands beside the stack's send refusal, and the next press drops only its own" <|
            \_ ->
                apply [ Main.SendPressed "s2", refused 1 "nothing to send", press, refused 2 rexFailure ]
                    (loaded [ Fixtures.closable "s2" [ answered "c4" ] ])
                    |> Expect.all
                        [ refusalLine "Not sent: nothing to send" 1
                        , refusalLine ("Not applied: " ++ rexFailure) 1
                        , apply [ press ] >> refusalLine "Not sent: nothing to send" 1
                        , apply [ press ] >> refusalLine ("Not applied: " ++ rexFailure) 0
                        ]
        ]


reloading : Test
reloading =
    describe "a close kept across a reload"
        [ test "is posted again under its change id, from the new page" <|
            \_ ->
                Main.requestsFor (reloaded [ press, failed 1 ]) Main.Started
                    |> Fixtures.sameRequests
                        [ Api.closeRequest "page-2" "page-1:1" "s2"
                        , Api.boardRequest "page-2" 0 Nothing
                        , Api.backlogRequest "page-2"
                        ]
        , test "shows no button and marks the stack on the board the new page gets" <|
            \_ ->
                reloaded [ press ]
                    |> apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 [ closableSession ])) ]
                    |> closing
        , describe "and then refused says why on its stack, with no page notice"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            reloaded [ press ]
                                |> apply msgs
                                |> Expect.all [ refusedOnStack, .notice >> Expect.equal Nothing ]
                )
                [ ( "when the reply follows the board", [ Main.BoardLoaded Nothing (Ok (boardOf 1 [ closableSession ])), refused 1 rexFailure ] )
                , ( "when the reply comes before the board", [ refused 1 rexFailure, Main.BoardLoaded Nothing (Ok (boardOf 1 [ closableSession ])) ] )
                ]
            )
        ]



-- THE PAGE


rexFailure : String
rexFailure =
    "rex could not close the tab: Error: no server"


closableSession : Board.Session
closableSession =
    Fixtures.closable "s2" []


notClosable : Board.Session
notClosable =
    { closableSession | closable = False }


outstanding : Board.Session
outstanding =
    { notClosable | cards = [ card "c4" ] }


landedWithC4 : Board.Session
landedWithC4 =
    Fixtures.closable "s2" [ card "c4" ]


notLandedWithC4 : Board.Session
notLandedWithC4 =
    { landedWithC4 | landNote = Nothing, closable = False }


card : String -> Board.Card
card cardId =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = cardId }


answered : String -> Board.Card
answered cardId =
    let
        base : Board.Card
        base =
            card cardId
    in
    { base | status = Board.Answered, answer = "8080" }


cardWith : Board.Status -> String -> Board.Card
cardWith status cardId =
    let
        base : Board.Card
        base =
            card cardId
    in
    { base | status = status }


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }


loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)) ] Fixtures.fresh


start : Main.Model
start =
    loaded [ closableSession ]


{-| A page loaded anew, finding what these messages on `start` left in storage.
-}
reloaded : List Main.Msg -> Main.Model
reloaded msgs =
    let
        stored : List Encode.Value
        stored =
            List.foldl
                (\msg ( model, held ) ->
                    ( apply [ msg ] model, List.foldl Fixtures.storageWrite held (Main.unsentWritesFor model msg) )
                )
                ( start, [] )
                msgs
                |> Tuple.second
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (Encode.encode 0 (Encode.list identity stored)), touch = False, connection = Fixtures.connection }
        |> Tuple.first


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


press : Main.Msg
press =
    Main.ClosePressed "s2"


closeRequest : Int -> Api.Request
closeRequest n =
    Api.closeRequest "page-1" ("page-1:" ++ String.fromInt n) "s2"


landed : Int -> Int -> Main.Msg
landed n seq =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) (Sync.Landed seq)


failed : Int -> Main.Msg
failed n =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) Sync.Failed


{-| Docket's 409 to the change with this number; a reloaded page's stored change
keeps the number the first page gave it.
-}
refused : Int -> String -> Main.Msg
refused n why =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n)
        (Api.changeResult
            (Http.BadStatus_ { url = "", statusCode = 409, statusText = "", headers = Dict.empty }
                (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))
            )
        )



-- THE WORK TAB


{-| Docket started session s1 "Fix fonts" in "/w/shop", which runs and has no
threads; the owner is on the Work tab.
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
                                    >> Fixtures.childrenAre
                                        [ Fixtures.Holds (dataPart "label")
                                        , Fixtures.Holds (dataPart "status")
                                        , Fixtures.Holds (dataPart "landing")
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
                            |> Fixtures.childrenAre
                                [ Fixtures.Empty
                                , Fixtures.Holds (Selector.class "idle-flag")
                                , Fixtures.Empty
                                , Fixtures.Empty
                                , Fixtures.Empty
                                , Fixtures.Holds (dataPart "remove")
                                ]
               , test "a session whose process is gone keeps a line under its folder's project, with its note, no status, Close tab and Remove" <|
                    \_ ->
                        onWork [] [ landedFonts ]
                            |> Expect.all
                                [ view >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ Selector.exactText "shop" ]
                                , lineReads "label" "Fix fonts"
                                , lineReads "landing" "landed"
                                , workLine >> Query.hasNot [ dataPart "status" ]
                                , underButtons [ "Close tab", "Remove" ]
                                ]
               , test "a session with lines in two projects shows its note and buttons on both" <|
                    \_ ->
                        apply
                            [ Main.BoardLoaded Nothing (Ok (workBoard 1 [ fontsRunning ] [ Fixtures.unitIn "docket" "s1" "dk-1", Fixtures.unitIn "shop" "s1" "dk-2" ] [ landedFonts ]))
                            , Main.TabOpened "work"
                            ]
                            Fixtures.fresh
                            |> view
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
                                , view >> Query.find [ dataPart "header" ] >> Query.has [ Selector.attribute (Html.Attributes.attribute "data-blocked" "false") ]
                                , view >> Query.find [ dataPiece "tabs" ] >> Query.find [ Selector.attribute (Html.Attributes.href "/work") ] >> Query.has [ Selector.exactText "Work" ]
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
                                , view >> Query.findAll [ dataPart "landing" ] >> Query.count (Expect.equal row.notes)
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
              , session = { restartFailed | cards = [ cardWith Board.Sent "c4" ] }
              , buttons = [ "Remove" ]
              , notes = 1
              }
            , { name = "Close tab and Remove for a landed session with a sent thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | cards = [ cardWith Board.Sent "c4" ] }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 1
              }
            , { name = "Close tab and Remove for a landed session with a withdrawn thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | cards = [ cardWith Board.Withdrawn "c4" ] }
              , buttons = [ "Close tab", "Remove" ]
              , notes = 1
              }
            , { name = "the note alone for a session with a parked thread"
              , running = [ fontsRunning ]
              , session = { landedFonts | closable = False, cards = [ cardWith Board.Later "c4" ] }
              , buttons = []
              , notes = 1
              }
            , { name = "the note alone for a session with an answered thread not yet sent"
              , running = [ fontsRunning ]
              , session = { landedFonts | closable = False, cards = [ cardWith Board.Answered "c4" ] }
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
                            |> view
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
                    |> Event.expect (Main.ClosePressed "s1")
        , test "after the press Not sent yet stands in the button's place, before Remove" <|
            \_ ->
                onWork [ fontsRunning ] [ landedFonts ]
                    |> apply [ Main.ClosePressed "s1" ]
                    |> Expect.all
                        [ underButtons [ "Remove" ]
                        , workAbout
                            >> Fixtures.childrenAre
                                [ Fixtures.Empty
                                , Fixtures.Empty
                                , Fixtures.Empty
                                , Fixtures.Holds (dataPart "unsent")
                                , Fixtures.Empty
                                , Fixtures.Holds (dataPart "remove")
                                ]
                        , workAbout >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        ]
        , test "a refused close says why between the button, which is back, and Remove, also after a new board" <|
            \_ ->
                onWork [ fontsRunning ] [ landedFonts ]
                    |> apply
                        [ Main.ClosePressed "s1"
                        , refused 1 "rex could not close the tab: no server running"
                        , Main.BoardLoaded Nothing (Ok (workBoard 2 [ fontsRunning ] [] [ landedFonts ]))
                        ]
                    |> Expect.all
                        [ underButtons [ "Close tab", "Remove" ]
                        , workAbout
                            >> Fixtures.childrenAre
                                [ Fixtures.Empty
                                , Fixtures.Empty
                                , Fixtures.Holds (dataPart "close")
                                , Fixtures.Empty
                                , Fixtures.Holds (dataPart "refused")
                                , Fixtures.Holds (dataPart "remove")
                                ]
                        , workAbout >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText "Not applied: rex could not close the tab: no server running" ]
                        , workLine >> Query.hasNot [ dataPart "unsent" ]
                        ]
        ]


{-| The line of s1, which no process holds, with its close not yet taken when a
board arrives on which s1 has no note and cannot be closed, as when docket has
closed the tab and the reply is lost.
-}
workUnsentWindow : Test
workUnsentWindow =
    let
        closedUnheard : Main.Msg
        closedUnheard =
            Main.BoardLoaded Nothing (Ok (workBoard 2 [] [] [ { landedFonts | closable = False, landNote = Nothing } ]))

        pressed : Main.Model
        pressed =
            onWork [] [ landedFonts ]
                |> apply [ Main.ClosePressed "s1" ]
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
                    |> apply [ Main.RemovePressed "s1", closedUnheard ]
                    |> workAbout
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Fix fonts from the docket?" ]
        , test "takes the question with it when it goes, so the session is not asked about when it is back and idle" <|
            \_ ->
                let
                    tabClosed : Int -> Main.Msg
                    tabClosed seq =
                        Main.BoardLoaded Nothing (Ok (workBoard seq [] [] [ { landedFonts | closable = False, landNote = Nothing } ]))
                in
                pressed
                    |> apply
                        [ Main.RemovePressed "s1"
                        , tabClosed 2
                        , landed 1 3
                        , tabClosed 3
                        , Main.BoardLoaded Nothing (Ok (workBoard 4 [ fontsRunning ] [] [ { restartFailed | landNote = Nothing } ]))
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
                            |> apply (row.before ++ [ Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ] ++ row.after)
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
            [ { name = "while a close is not yet taken", before = [ Main.ClosePressed "s1" ], after = [], says = "Not sent yet", unsent = 1 }
            , { name = "after a refused close", before = [ Main.ClosePressed "s1", refused 1 "no server" ], after = [], says = "Not sent yet", unsent = 1 }
            , { name = "and they do not come back when docket refuses the remove"
              , before = [ Main.ClosePressed "s1", refused 1 "no server" ]
              , after = [ Main.ChangeReplied "page-1:2" (Sync.Refused "disk full"), Main.BoardLoaded Nothing (Ok (workBoard 2 [ fontsRunning ] [] [ { restartFailed | closable = True } ])) ]
              , says = "Not sent: disk full"
              , unsent = 0
              }
            ]
            ++ [ test "nor does the note of the id the removed session goes on under through /clear show" <|
                    \_ ->
                        onWork [ fontsRunning ] [ landedFonts ]
                            |> apply
                                [ Main.RemovePressed "s1"
                                , Main.RemoveConfirmed "s1"
                                , Main.BoardLoaded Nothing (Ok (workBoard 2 [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ] [] [ { landedFonts | session = "s2" } ]))
                                ]
                            |> Expect.all
                                [ workAbout >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts" ]
                                , workLine >> Query.hasNot [ dataPart "landing" ]
                                ]
               , test "once docket refuses the remove, the id it goes on under shows its note, Close tab and Remove beside the refusal" <|
                    \_ ->
                        onWork [ fontsRunning ] [ landedFonts ]
                            |> apply
                                [ Main.RemovePressed "s1"
                                , Main.RemoveConfirmed "s1"
                                , Main.ChangeReplied "page-1:1" (Sync.Refused "unknown session s1")
                                , Main.BoardLoaded Nothing (Ok (workBoard 2 [ { fontsRunning | session = "s2", formerly = [ "s1" ] } ] [] [ { landedFonts | session = "s2" } ]))
                                ]
                            |> Expect.all
                                [ workAbout >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts", Selector.exactText "Not sent: unknown session s1" ]
                                , lineReads "landing" "landed"
                                , underButtons [ "Close tab", "Remove" ]
                                , workAbout
                                    >> Fixtures.childrenAre
                                        [ Fixtures.Holds (dataPart "removed")
                                        , Fixtures.Empty
                                        , Fixtures.Holds (dataPart "close")
                                        , Fixtures.Empty
                                        , Fixtures.Empty
                                        , Fixtures.Holds (dataPart "remove")
                                        ]
                                ]
               ]
        )


fontsRunning : Board.Running
fontsRunning =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop" }


{-| s1 "Fix fonts", landed, with its tab left open.
-}
landedFonts : Board.Session
landedFonts =
    let
        base : Board.Session
        base =
            Fixtures.closable "s1" []
    in
    { base | project = "/w/shop", name = Just "Fix fonts" }


{-| s1 idle since 10:42 UTC on the day of the page's last reply, its restart
failed.
-}
restartFailed : Board.Session
restartFailed =
    { landedFonts
        | landNote = Just "restart failed: rex could not open the tab: no such folder"
        , closable = False
        , idleSince = Just (Time.millisToPosix 1798195320000)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done." ] ]
    }


workBoard : Int -> List Board.Running -> List Board.Unit -> List Board.Session -> Board.Board
workBoard seq running units sessions =
    { notifications = Nothing, undo = Nothing, seq = seq, home = "", running = running, prefixes = [], units = units, sessions = sessions }


onWork : List Board.Running -> List Board.Session -> Main.Model
onWork running sessions =
    apply
        [ Main.BoardLoaded Nothing (Ok (workBoard 1 running [] sessions))
        , Main.ReplyTimed (Time.millisToPosix 1798207140000)
        , Main.TabOpened "work"
        ]
        Fixtures.fresh


workLine : Main.Model -> Query.Single Main.Msg
workLine =
    view >> Query.find [ dataPiece "work-session" ]


workAbout : Main.Model -> Query.Single Main.Msg
workAbout =
    workLine >> Query.find [ dataPart "about" ]


lineReads : String -> String -> Main.Model -> Expectation
lineReads part words =
    workLine >> Query.find [ dataPart part ] >> Query.has [ Selector.exactText words ]


{-| The buttons under the line, in order.
-}
underButtons : List String -> Main.Model -> Expectation
underButtons want =
    workAbout
        >> Query.findAll [ Selector.tag "button" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\index words -> Query.index index >> Query.has [ Selector.exactText words ]) want
            )



-- THE VIEW


view : Main.Model -> Query.Single Main.Msg
view model =
    Main.view model |> Query.fromHtml


stackOf : String -> Main.Model -> Query.Single Main.Msg
stackOf session =
    view >> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]


closeButton : List Selector
closeButton =
    [ Selector.tag "button", Selector.containing [ Selector.exactText "Close tab" ] ]


buttons : String -> Int -> Main.Model -> Expectation
buttons session want =
    stackOf session >> Query.findAll closeButton >> Query.count (Expect.equal want)


unmarked : String -> Main.Model -> Expectation
unmarked session =
    stackOf session >> Query.hasNot [ dataPart "unsent" ]


unrefused : String -> Main.Model -> Expectation
unrefused session =
    stackOf session >> Expect.all [ Query.has [ Selector.exactText session ], Query.hasNot [ dataPart "refused" ] ]


{-| s2 with its close not yet confirmed: no button, and the stack marked.
-}
closing : Main.Model -> Expectation
closing =
    Expect.all
        [ buttons "s2" 0
        , stackOf "s2" >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
        ]


{-| s2 after its close was refused for rex: the reason, still landed, the button
back and no mark.
-}
refusedOnStack : Main.Model -> Expectation
refusedOnStack =
    Expect.all
        [ stackOf "s2" >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText ("Not applied: " ++ rexFailure) ]
        , stackOf "s2" >> Query.find [ dataPart "landing" ] >> Query.has [ Selector.exactText "landed" ]
        , buttons "s2" 1
        , unmarked "s2"
        ]


refusalLine : String -> Int -> Main.Model -> Expectation
refusalLine line want =
    stackOf "s2"
        >> Query.findAll [ dataPart "refused", Selector.containing [ Selector.exactText line ] ]
        >> Query.count (Expect.equal want)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)
