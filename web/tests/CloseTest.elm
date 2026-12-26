module CloseTest exposing (suite)

{-| Closing the tab of a session docket started, from its stack: when the button
is offered, what a press posts and shows, and what each reply leaves.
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
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "closing a session's tab"
        [ offered
        , pressing
        , inPlace
        , accepted
        , refusals
        , reloading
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
