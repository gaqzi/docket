module RemoveTest exposing (suite)

{-| Removing a session from its stack: the question it asks, what Yes posts and
shows, how long the line "Removed S" stays, and what Undo and a reload leave.

Session s1 has card c1 open and card c2 answered, not sent; s2 has card c5.

-}

import Api
import Board
import Dict
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "removing a session"
        [ asking
        , answering
        , escaping
        , saying
        , line
        , inPlace
        , landed
        , unnamed
        , otherLog
        , partial
        , returned
        , refusals
        , reloading
        , undoing
        , codecs
        ]


asking : Test
asking =
    describe "the Remove button"
        [ describe "is on every stack and asks there, with Yes and No"
            (List.map
                (\( name, session ) ->
                    test name <|
                        \_ ->
                            loaded [ session, s2 ]
                                |> steps [ Click session.session "Remove" ]
                                    (Expect.all
                                        [ questionIn session.session
                                        , questions 1
                                        , stacks session.session 1
                                        , removedLines 0
                                        ]
                                    )
                )
                [ ( "on a plain stack", s1 )
                , ( "on the stack of a session docket started", Fixtures.closable "s3" [ card "c7" ] )
                , ( "on the stack of a session docket started with no card", Fixtures.closable "s3" [] )
                ]
            )
        , test "asks one question at a time: the last one pressed" <|
            \_ ->
                start
                    |> steps [ Click "s1" "Remove", Click "s2" "Remove" ]
                        (Expect.all [ questions 1, questionIn "s2" ])
        , test "pressing it sends nothing and stores nothing" <|
            \_ ->
                start
                    |> withMsg (Click "s1" "Remove")
                        (\msg ->
                            Expect.all
                                [ \m -> Main.requestsFor m msg |> Expect.equal []
                                , \m -> Main.unsentWritesFor m msg |> Expect.equal []
                                ]
                        )
        , test "the question stays over a changes reply that still holds the session" <|
            \_ ->
                start
                    |> steps [ Click "s1" "Remove", Say (changed 2 [ s1 ]) ] (questionIn "s1")
        , describe "the question is forgotten once the board no longer holds the session"
            (List.map
                (\( name, gone ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps [ Click "s1" "Remove", Say gone, Say (whole 3 [ s1, s2 ]) ]
                                    (Expect.all [ stacks "s1" 1, questions 0 ])
                )
                [ ( "after a whole board without it", whole 2 [ s2 ] )
                , ( "after a changes reply that says it was removed", removedReply 2 "s1" )
                ]
            )
        , test "leaves the card keys as they are" <|
            \_ ->
                start
                    |> steps [ Say (Main.CardMoved "c1"), Click "s1" "Remove" ]
                        (\m ->
                            Expect.all
                                [ questions 1
                                , key "j" >> Expect.equal (Ok (Main.CardMoved "c2"))
                                ]
                                m
                        )
        ]


answering : Test
answering =
    describe "an answer to the question"
        [ test "No closes it, sends nothing, stores nothing and leaves the page as it was" <|
            \_ ->
                start
                    |> steps [ Click "s1" "Remove" ]
                        (withMsg (Click "s1" "No")
                            (\msg asked ->
                                let
                                    after : Main.Model
                                    after =
                                        apply [ msg ] asked
                                in
                                Expect.all
                                    [ \_ -> Main.requestsFor asked msg |> Expect.equal []
                                    , \_ -> Main.unsentWritesFor asked msg |> Expect.equal []
                                    , \_ -> questions 0 after
                                    , \_ -> stacks "s1" 1 after
                                    , \_ -> removedLines 0 after
                                    , \_ ->
                                        Main.encodeModel after
                                            |> Encode.encode 0
                                            |> Expect.equal (Encode.encode 0 (Main.encodeModel start))
                                    ]
                                    ()
                            )
                        )
        , test "Yes posts one remove under the page's next change id" <|
            \_ ->
                start
                    |> steps [ Click "s1" "Remove" ]
                        (withMsg (Click "s1" "Yes")
                            (\msg m -> Main.requestsFor m msg |> Fixtures.sameRequests [ removeRequest 1 "s1" [ "c1", "c2" ] ])
                        )
        , test "Yes puts the line in the stack's place at once, marked not sent" <|
            \_ ->
                start
                    |> steps (remove "s1")
                        (Expect.all [ pendingLine "s1", questions 0, stacks "s2" 1 ])
        , test "Yes on a session docket started takes its stack away too" <|
            \_ ->
                loaded [ Fixtures.closable "s3" [ card "c7" ], s2 ]
                    |> steps (remove "s3") (pendingLine "s3")
        , test "a failed attempt leaves the line marked and is sent again with its change id" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (failed 1) ])
                        (Expect.all
                            [ pendingLine "s1"
                            , \m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ removeRequest 1 "s1" [ "c1", "c2" ] ]
                            ]
                        )
        , test "a resend names the cards held at Yes, not one that came after" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (failed 1), Say (changed 2 [ withNewCard ]) ])
                        (\m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ removeRequest 1 "s1" [ "c1", "c2" ] ])
        , test "while not yet taken it hides the session, a new card too" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (changed 2 [ withNewCard ]) ])
                        (Expect.all
                            [ pendingLine "s1"
                            , view >> Query.findAll [ Selector.id "card-c3" ] >> Query.count (Expect.equal 0)
                            ]
                        )
        , test "a 5xx is retried unseen" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (replied 1 503 "no") ])
                        (Expect.all
                            [ pendingLine "s1"
                            , \m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ removeRequest 1 "s1" [ "c1", "c2" ] ]
                            ]
                        )
        ]


escaping : Test
escaping =
    describe "Escape"
        [ test "closes the question and sends nothing" <|
            \_ ->
                start
                    |> steps [ Click "s1" "Remove" ]
                        (\m ->
                            Expect.all
                                [ \_ -> Main.requestsFor m Main.EscapePressed |> Expect.equal []
                                , \_ -> questions 0 (apply [ Main.EscapePressed ] m)
                                , \_ -> stacks "s1" 1 (apply [ Main.EscapePressed ] m)
                                ]
                                ()
                        )
        , describe "closes what lies over the board first, and the question last"
            (List.map
                (\( name, open, isOpen ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps [ Click "s1" "Remove", Say open ]
                                    (\m ->
                                        let
                                            once : Main.Model
                                            once =
                                                apply [ Main.EscapePressed ] m
                                        in
                                        Expect.all
                                            [ \_ -> isOpen m |> Expect.equal True
                                            , \_ -> isOpen once |> Expect.equal False
                                            , \_ -> questions 1 once
                                            , \_ -> questions 0 (apply [ Main.EscapePressed ] once)
                                            ]
                                            ()
                                    )
                )
                [ ( "the key list", Main.KeyListToggled, .keyList )
                , ( "the bead", Main.BeadOpened "sh-12" "/work/p", .bead >> (/=) Nothing )
                , ( "the start form", Main.StartOpened, .start >> .shown )
                , ( "the Report window", Main.ReportOpened, .reporter >> (/=) Nothing )
                , ( "the file", Main.FileOpened "s1" "web/cart.go" Nothing, .file >> (/=) Nothing )
                ]
            )
        ]


saying : Test
saying =
    describe "what a removed session no longer counts in"
        [ test "the tab title" <|
            \_ ->
                start
                    |> steps (remove "s1")
                        (\m ->
                            ( (Main.document start).title, (Main.document m).title )
                                |> Expect.equal ( "(2) docket", "(1) docket" )
                        )
        , test "the tab title, once docket took the remove, over a board that still holds the session" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (taken 1 5) ])
                        (Main.document >> .title >> Expect.equal "(1) docket")
        , test "the masthead's counts" <|
            \_ ->
                start
                    |> steps (remove "s1")
                        (view
                            >> Query.find [ dataPart "summary" ]
                            >> Query.has [ Selector.exactText "1 stack: 1 open, 0 answered, 0 parked" ]
                        )
        , test "the Threads tab's count" <|
            \_ ->
                start
                    |> steps (remove "s1")
                        (\m ->
                            ( start, m )
                                |> Expect.all
                                    [ Tuple.first >> tabReads "Threads (2)"
                                    , Tuple.second >> tabReads "Threads (1)"
                                    ]
                        )
        , test "the Work tab's count, which takes in the session's blocked unit once it has no thread" <|
            \_ ->
                unitUnderS1
                    |> steps (remove "s1")
                        (\m ->
                            ( unitUnderS1, m )
                                |> Expect.all
                                    [ Tuple.first >> tabReads "Work"
                                    , Tuple.second >> tabReads "Work (1 blocked)"
                                    ]
                        )
        , test "the tab title's blocked count, which takes in the session's blocked unit once it has no thread" <|
            \_ ->
                unitUnderS1
                    |> steps (remove "s1")
                        (\m ->
                            ( (Main.document unitUnderS1).title, (Main.document m).title )
                                |> Expect.equal ( "(2) docket", "(1, 1 blocked) docket" )
                        )
        , test "its waiting flag is not drawn" <|
            \_ ->
                let
                    flagged : Board.Session
                    flagged =
                        { s1 | waiting = Just { waitingFor = "permission", message = "", messageDoc = [] } }
                in
                loaded [ flagged, s2 ]
                    |> steps (remove "s1")
                        (Expect.all
                            [ pendingLine "s1"
                            , view >> Query.findAll [ dataPart "waiting" ] >> Query.count (Expect.equal 0)
                            ]
                        )
        , test "none of its cards is drawn" <|
            \_ ->
                start
                    |> steps (remove "s1")
                        (view
                            >> Expect.all
                                [ Query.findAll [ Selector.id "card-c1" ] >> Query.count (Expect.equal 0)
                                , Query.findAll [ Selector.id "card-c2" ] >> Query.count (Expect.equal 0)
                                , Query.findAll [ Selector.id "card-c5" ] >> Query.count (Expect.equal 1)
                                ]
                        )
        , describe "no key acts on a card it had focused"
            (List.map
                (\( name, focus, press ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (Say (Main.CardMoved focus) :: remove "s1")
                                    (\m -> key press m |> Result.toMaybe |> Expect.equal Nothing)
                )
                [ ( "p parks nothing", "c1", "p" )
                , ( "t types nowhere", "c1", "t" )
                , ( "a picks nothing", "c1", "a" )
                ]
            )
        , test "a focused card of another stack keeps its keys" <|
            \_ ->
                start
                    |> steps (Say (Main.CardMoved "c5") :: remove "s1")
                        (key "p" >> Expect.equal (Ok (Main.ParkKeyed "c5")))
        , test "no key acts on a focused card once a changes reply says its session was removed" <|
            \_ ->
                start
                    |> steps [ Say (Main.CardMoved "c1"), Say (removedReply 2 "s1") ]
                        (key "p" >> Result.toMaybe >> Expect.equal Nothing)
        , test "the next card key goes to a card still shown" <|
            \_ ->
                start
                    |> steps (remove "s1") (key "j" >> Expect.equal (Ok (Main.CardMoved "c5")))
        ]


line : Test
line =
    describe "the line"
        [ test "stands where the stack stood, between the others of its lane" <|
            \_ ->
                loaded [ s1, s2, s3 ]
                    |> steps (remove "s2") (laneReads 0 [ Stack "s1", Removed "s2", Stack "s3" ])
        , test "keeps its place once docket has dropped the session" <|
            \_ ->
                loaded [ s1, s2, s3 ]
                    |> steps (remove "s2" ++ [ Say (taken 1 5), Say (removedReply 5 "s2") ])
                        (laneReads 0 [ Stack "s1", Removed "s2", Stack "s3" ])
        , test "stands once for each of two removed sessions" <|
            \_ ->
                loaded [ s1, s2, s3 ]
                    |> steps (remove "s1" ++ remove "s3")
                        (laneReads 0 [ Removed "s1", Stack "s2", Removed "s3" ])
        , describe "keeps the lane of its last stack, and goes with it"
            (List.map
                (\( name, others, lanesLeft ) ->
                    test name <|
                        \_ ->
                            loaded ({ s1 | project = "/work/a" } :: others)
                                |> steps (remove "s1" ++ [ Say (taken 1 5), Say (removedReply 5 "s1") ])
                                    (\m ->
                                        Expect.all
                                            [ \_ -> lanes (1 + lanesLeft) m
                                            , \_ -> laneReads 0 [ Removed "s1" ] m
                                            , \_ -> laneNamed 0 "/work/a" m
                                            , \_ -> lanes lanesLeft (apply [ changed 6 [] ] m)
                                            , \_ -> removedLines 0 (apply [ changed 6 [] ] m)
                                            ]
                                            ()
                                    )
                )
                [ ( "with another lane on the board", [ s2 ], 1 )
                , ( "when it was the only stack on the board", [], 0 )
                ]
            )
        ]


inPlace : Test
inPlace =
    describe "with c5 of s2 focused below s1"
        [ describe "a line that goes leaves an empty node in its place"
            (List.map
                (\( name, first, ( list, held ) ) ->
                    test name <|
                        \_ ->
                            loaded [ first, s2 ]
                                |> steps
                                    (Say (Main.CardFocused "c5")
                                        :: remove "s1"
                                        ++ [ Say (taken 1 5), Say (removedReply 5 "s1"), Say (changed 6 []) ]
                                    )
                                    (Expect.all
                                        [ removedLines 0
                                        , view >> Query.has [ Selector.id "card-c5" ]
                                        , view >> Query.find [ list ] >> Fixtures.childrenAre [ Fixtures.Empty, Fixtures.Holds held ]
                                        ]
                                    )
                )
                [ ( "among the stacks of its lane", s1, ( Selector.class "board-stacks", dataPiece "stack" ) )
                , ( "among the lanes, when it was the last thing in its lane", { s1 | project = "/work/a" }, ( dataPiece "lanes", dataPiece "board" ) )
                ]
            )
        , test "a pick on c5 while the remove is out, then a refusal, keeps the stack's place, and its cards come back in their old order, not the board's" <|
            \_ ->
                let
                    inSource : String -> Board.Card -> Board.Card
                    inSource source c =
                        { c | source = source }

                    full : Board.Session
                    full =
                        { s1 | cards = [ inSource "build" (card "c1"), inSource "deploy" (card "c2"), inSource "build" (card "c3") ] }

                    -- The page keeps c3 where the source of c1 stood, above c2.
                    cut : Board.Session
                    cut =
                        { full | cards = [ inSource "build" (cardWith Board.Withdrawn "c1"), inSource "deploy" (card "c2"), inSource "build" (card "c3") ] }
                in
                loaded [ full, s2 ]
                    |> steps
                        (Say (Main.CardFocused "c5")
                            :: Say (changed 2 [ cut ])
                            :: remove "s1"
                            ++ [ Say (Main.AnswerPressed "c5" "9090"), Say (unknown 1), Say (changed 3 [ cut ]) ]
                        )
                        (Expect.all
                            [ laneReads 0 [ Stack "s1", Stack "s2" ]
                            , view
                                >> Query.findAll [ dataPiece "card" ]
                                >> Expect.all
                                    [ Query.count (Expect.equal 3)
                                    , Query.index 0 >> Query.has [ Selector.id "card-c3" ]
                                    , Query.index 1 >> Query.has [ Selector.id "card-c2" ]
                                    , Query.index 2 >> Query.has [ Selector.id "card-c5" ]
                                    ]
                            , key "h" >> Expect.equal (Ok (Main.CardMoved "c3"))
                            ]
                        )
        ]


landed : Test
landed =
    describe "a remove docket took at seq 5"
        [ describe "keeps its line, no longer marked, up to a board at that seq"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ List.map Say msgs) (takenLine "s1")
                )
                [ ( "before any newer board", [ taken 1 5 ] )
                , ( "over an older board that still holds the session", [ taken 1 5, whole 4 [ s1, s2 ] ] )
                , ( "over a whole board at that seq", [ taken 1 5, whole 5 [ s2 ] ] )
                , ( "over a whole board at that seq, loaded twice", [ taken 1 5, whole 5 [ s2 ], whole 5 [ s2 ] ] )
                , ( "over a changes reply at that seq", [ taken 1 5, removedReply 5 "s1" ] )
                , ( "when the reply comes after the board at that seq", [ removedReply 5 "s1", taken 1 5 ] )
                , ( "when the reply comes after a whole board at that seq", [ whole 5 [ s2 ], taken 1 5 ] )
                ]
            )
        , describe "loses its line to a board past that seq"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ List.map Say msgs) (Expect.all [ removedLines 0, stacks "s1" 0 ])
                )
                [ ( "from a changes reply", [ taken 1 5, removedReply 5 "s1", changed 6 [] ] )
                , ( "from a whole board", [ taken 1 5, whole 6 [ s2 ] ] )
                , ( "that came before the reply", [ whole 6 [ s2 ], taken 1 5 ] )
                ]
            )
        ]


unnamed : Test
unnamed =
    describe "a remove docket took, with a card it did not name"
        [ describe "draws the session with that card only, and no line"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ List.map Say msgs) (backWith [ "c3" ] [ "c1", "c2" ])
                )
                [ ( "on a board that comes after the reply", [ taken 1 3, changed 3 [ withNewCardOnly ] ] )
                , ( "on a board that came before the reply", [ changed 2 [ withNewCard ], taken 1 3 ] )
                , ( "on a board older than the remove that still holds the named cards", [ taken 1 5, changed 2 [ withNewCard ] ] )
                ]
            )
        , test "counts none of the named cards" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (changed 2 [ withNewCard ]), Say (taken 1 3) ])
                        (\m ->
                            Expect.all
                                [ \_ -> (Main.document m).title |> Expect.equal "(2) docket"
                                , \_ ->
                                    view m
                                        |> Query.find [ dataPart "summary" ]
                                        |> Query.has [ Selector.exactText "2 stacks: 2 open, 0 answered, 0 parked" ]
                                ]
                                ()
                        )
        , test "offers no Send of a named answer" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (changed 2 [ withNewCard ]), Say (taken 1 3), Say (Main.CardMoved "c3") ])
                        (shifted "S" >> Result.toMaybe >> Expect.equal Nothing)
        , describe "keeps the line while the board holds no unsent card but the named ones"
            (List.map
                (\( name, session, msgs ) ->
                    test name <|
                        \_ ->
                            loaded [ session, s2 ]
                                |> steps (remove session.session ++ List.map Say msgs) (takenLine session.session)
                )
                [ ( "with an unnamed card already sent"
                  , s1
                  , [ taken 1 5, whole 5 [ { s1 | cards = [ cardWith Board.Withdrawn "c1", cardWith Board.Withdrawn "c2", cardWith Board.Sent "c3" ] }, s2 ] ]
                  )
                , ( "for a session docket started with no card", Fixtures.closable "s3" [], [ taken 1 5 ] )
                ]
            )
        ]


otherLog : Test
otherLog =
    describe "a whole board from another log"
        [ describe "forgets the remove and shows the session as the board says"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ msgs)
                                    (Expect.all
                                        [ backWith [ "c1", "c2" ] []
                                        , view >> Query.findAll [ dataPart "refused" ] >> Query.count (Expect.equal 0)
                                        ]
                                    )
                )
                [ ( "a taken one, at a seq below the page's"
                  , [ Say (taken 1 5), Say (whole 5 [ s2 ]), Say (whole 3 [ s1, s2 ]) ]
                  )
                , ( "a taken one, at the page's seq with another tag"
                  , [ Say (taken 1 5), Say (wholeTagged "a" 5 [ s2 ]), Say (wholeTagged "b" 5 [ s1, s2 ]) ]
                  )
                , ( "a refused one, at a seq below the page's"
                  , [ Say (whole 5 [ s1, s2 ]), Say (unknown 1), Say (whole 3 [ s1, s2 ]) ]
                  )
                , ( "a refused one, at the page's seq with another tag"
                  , [ Say (wholeTagged "a" 5 [ s1, s2 ]), Say (unknown 1), Say (wholeTagged "b" 5 [ s1, s2 ]) ]
                  )
                ]
            )
        , describe "is not what a board of the same log is, which keeps the line"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ List.map Say msgs) (takenLine "s1")
                )
                [ ( "at the page's seq with the same tag", [ taken 1 5, wholeTagged "a" 5 [ s2 ], wholeTagged "a" 5 [ s1, s2 ] ] )
                , ( "above the page's seq with another tag", [ wholeTagged "a" 3 [ s1, s2 ], taken 1 5, wholeTagged "b" 4 [ s1, s2 ] ] )
                ]
            )
        ]


partial : Test
partial =
    describe "a changes reply that says a session was removed"
        [ describe "drops it, with no line"
            (List.map
                (\( name, session ) ->
                    test name <|
                        \_ ->
                            loaded [ session, s2 ]
                                |> steps [ Say (removedReply 2 session.session) ]
                                    (Expect.all
                                        [ stacks session.session 0
                                        , removedLines 0
                                        , .board >> .sessions >> List.map .session >> Expect.equal [ "s2" ]
                                        , view >> Query.findAll [ dataPart "waiting" ] >> Query.count (Expect.equal 0)
                                        ]
                                    )
                )
                [ ( "a plain one", s1 )
                , ( "a waiting one docket started with no card"
                  , let
                        started : Board.Session
                        started =
                            Fixtures.closable "s3" []
                    in
                    { started | waiting = Just { waitingFor = "permission", message = "", messageDoc = [] } }
                  )
                ]
            )
        , test "adds no session the page does not hold" <|
            \_ ->
                loaded [ s2 ]
                    |> steps [ Say (removedReply 2 "s1") ]
                        (.board >> .sessions >> List.map .session >> Expect.equal [ "s2" ])
        ]


returned : Test
returned =
    describe "a removed session that posts again"
        [ test "shows its new card only, on a page that still held the old ones" <|
            \_ ->
                start
                    |> steps
                        (remove "s1"
                            ++ [ Say (taken 1 5)
                               , Say
                                    (changed 6
                                        [ { s1 | cards = [ cardWith Board.Withdrawn "c1", cardWith Board.Withdrawn "c2", card "c3" ] } ]
                                    )
                               ]
                        )
                        (Expect.all [ backWith [ "c3" ] [ "c1", "c2" ], questions 0 ])
        , test "shows its new card only after a reply dropped it" <|
            \_ ->
                start
                    |> steps [ Say (removedReply 5 "s1"), Say (changed 7 [ { s1 | cards = [ card "c3" ] } ]) ]
                        (backWith [ "c3" ] [ "c1", "c2" ])
        , test "is drawn once the reply lands on a page already past the remove" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (whole 7 [ { s1 | cards = [ card "c3" ] }, s2 ]) ])
                        (\m ->
                            Expect.all
                                [ \_ -> pendingLine "s1" m
                                , \_ -> backWith [ "c3" ] [ "c1", "c2" ] (apply [ taken 1 5 ] m)
                                ]
                                ()
                        )
        , describe "after its line went with no new board, is last for the l key as it is on the page"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps
                                    (Say (Main.CardFocused "c5")
                                        :: remove "s1"
                                        ++ List.map Say (msgs ++ [ changed 7 [ { s1 | cards = [ card "c3" ] } ] ])
                                    )
                                    (Expect.all
                                        [ view
                                            >> Query.findAll [ dataPiece "card" ]
                                            >> Expect.all
                                                [ Query.count (Expect.equal 2)
                                                , Query.index 0 >> Query.has [ Selector.id "card-c5" ]
                                                , Query.index 1 >> Query.has [ Selector.id "card-c3" ]
                                                ]
                                        , key "l" >> Expect.equal (Ok (Main.CardMoved "c3"))
                                        ]
                                    )
                )
                [ ( "when the reply came after a whole board past the remove", [ whole 6 [ s2 ], taken 1 5 ] )
                , ( "when the reply was to a retry, after a changes reply past the remove", [ failed 1, removedReply 6 "s1", taken 1 5 ] )
                ]
            )
        ]


refusals : Test
refusals =
    describe "a refused remove"
        [ describe "keeps the line, saying why, and the stack away"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (remove "s1" ++ Say (unknown 1) :: List.map Say msgs)
                                    (Expect.all [ refusedLine "s1", stacks "s1" 0 ])
                )
                [ ( "at the reply", [] )
                , ( "over a board at the seq of the refusal that holds the session", [ whole 1 [ s1, s2 ] ] )
                , ( "over a board redrawn at the seq of the refusal", [ redrawn ] )
                , ( "over a newer board without the session", [ whole 2 [ s2 ] ] )
                , ( "over a newer board whose cards of it are sent and withdrawn"
                  , [ changed 2 [ { s1 | cards = [ cardWith Board.Sent "c1", cardWith Board.Withdrawn "c2" ] } ] ]
                  )
                ]
            )
        , test "keeps the line over a newer board holding the session docket started with no card" <|
            \_ ->
                let
                    started : Board.Session
                    started =
                        Fixtures.closable "s3" []
                in
                loaded [ started, s2 ]
                    |> steps (remove "s3" ++ [ Say (replied 1 404 "unknown session s3"), Say (changed 2 [ started ]) ])
                        (Expect.all [ refusedLine "s3", stacks "s3" 0 ])
        , test "leaves no page notice and nothing to send" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (unknown 1) ])
                        (Expect.all
                            [ .notice >> Expect.equal Nothing
                            , view >> Query.findAll [ dataPiece "sync" ] >> Query.count (Expect.equal 0)
                            ]
                        )
        , test "goes once a newer board holds the session with a card, and the stack is drawn as before" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (unknown 1), Say (changed 2 [ s1 ]) ])
                        (Expect.all
                            [ backWith [ "c1", "c2" ] []
                            , questions 0
                            , view >> Query.findAll [ dataPart "refused" ] >> Query.count (Expect.equal 0)
                            , view >> Query.findAll [ dataPart "unsent" ] >> Query.count (Expect.equal 0)
                            ]
                        )
        , test "is forgotten when Remove is pressed again on the returned stack" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (unknown 1), Say (changed 2 [ s1 ]) ] ++ remove "s1")
                        (pendingLine "s1")
        ]


reloading : Test
reloading =
    describe "a remove kept across a reload"
        [ test "is posted again once, under its change id, from the new page" <|
            \_ ->
                start
                    |> reloaded (remove "s1" ++ [ Say (failed 1) ])
                        (\m ->
                            Expect.all
                                [ \_ ->
                                    Main.requestsFor m Main.Started
                                        |> Fixtures.sameRequests
                                            [ Api.Request "POST"
                                                "/api/sessions/s1/remove"
                                                [ ( "Docket-Page", "page-2" ), ( "Docket-Change", "page-1:1" ) ]
                                                (Just (bodyNaming [ "c1", "c2" ]))
                                                (Just 10000)
                                            , Api.boardRequest "page-2" 0 Nothing
                                            , Api.backlogRequest "page-2"
                                            ]
                                , \_ -> Main.requestsFor (apply [ taken 1 5 ] m) Main.RetryTicked |> Expect.equal []
                                ]
                                ()
                        )
        , test "keeps Undo off the cards it took" <|
            \_ ->
                start
                    |> reloaded (remove "s1")
                        (steps [ Say (Main.BoardLoaded Nothing (Ok (boardOf 1 (Just "c2") [ s1, s2 ]))), Say (taken 1 5) ]
                            (\m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal [])
                        )
        , describe "shows the line and no stack on the board the new page gets"
            (List.map
                (\( name, sessions ) ->
                    test name <|
                        \_ ->
                            start
                                |> reloaded (remove "s1")
                                    (steps [ Say (whole 1 sessions) ]
                                        (Expect.all
                                            [ pendingLine "s1"
                                            , laneNamed 0 "/work/p"
                                            , view >> Query.findAll [ Selector.id "card-c1" ] >> Query.count (Expect.equal 0)
                                            ]
                                        )
                                    )
                )
                [ ( "that still holds the session", [ s1, s2 ] )
                , ( "that no longer holds it", [ s2 ] )
                , ( "that holds no session", [] )
                ]
            )
        , test "keeps the stack's place on a board that still holds it" <|
            \_ ->
                loaded [ s1, s2, s3 ]
                    |> reloaded (remove "s2")
                        (steps [ Say (whole 1 [ s1, s2, s3 ]) ]
                            (laneReads 0 [ Stack "s1", Removed "s2", Stack "s3" ])
                        )
        , test "keeps the line at the remove's seq on the first board, when the reply landed before any board" <|
            \_ ->
                start
                    |> reloaded (remove "s1")
                        (steps [ Say (taken 1 5), Say (whole 5 [ s2 ]) ] (takenLine "s1"))
        , describe "docket already took leaves no line, and the stack as the board says"
            (List.map
                (\( name, sessions, shown ) ->
                    test name <|
                        \_ ->
                            start
                                |> reloaded (remove "s1" ++ [ Say (taken 1 5) ])
                                    (steps [ Say (whole 5 sessions) ]
                                        (Expect.all [ removedLines 0, stacks "s1" shown ])
                                    )
                )
                [ ( "without the session", [ s2 ], 0 )
                , ( "with the session", [ s1, s2 ], 1 )
                ]
            )
        , test "of a refused one leaves no line" <|
            \_ ->
                start
                    |> reloaded (remove "s1" ++ [ Say (unknown 1) ])
                        (steps [ Say (whole 1 [ s2 ]) ] (removedLines 0))
        , describe "and then refused says why on its line, with no page notice"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            start
                                |> reloaded (remove "s1")
                                    (steps (List.map Say msgs)
                                        (Expect.all [ refusedLine "s1", .notice >> Expect.equal Nothing ])
                                    )
                )
                [ ( "when the reply follows the board", [ whole 1 [ s2 ], unknown 1 ] )
                , ( "when the reply comes before the board", [ unknown 1, whole 1 [ s2 ] ] )
                ]
            )
        ]


undoing : Test
undoing =
    describe "Undo after a remove"
        [ describe "does not take back the remove"
            (List.map
                (\( name, before ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps (before ++ [ Say Main.UndoKeyed ])
                                    (\m ->
                                        Expect.all
                                            [ \_ -> removedLines 1 m
                                            , \_ -> stacks "s1" 0 m
                                            , \_ -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                                            ]
                                            ()
                                    )
                )
                [ ( "while it is out", remove "s1" )
                , ( "while it waits to be sent again", remove "s1" ++ [ Say (failed 1) ] )
                , ( "once docket took it", remove "s1" ++ [ Say (taken 1 5) ] )
                ]
            )
        , test "leaves a remove waiting to be sent again in the queue" <|
            \_ ->
                start
                    |> steps (remove "s1" ++ [ Say (failed 1), Say Main.UndoKeyed ])
                        (\m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ removeRequest 1 "s1" [ "c1", "c2" ] ])
        , test "leaves a remove queued behind another change in the queue" <|
            \_ ->
                start
                    |> steps (Say (Main.AnswerPressed "c5" "9090") :: remove "s1" ++ [ Say Main.UndoKeyed ])
                        (\m ->
                            Expect.all
                                [ \_ -> pendingLine "s1" m
                                , \_ -> Main.requestsFor m (taken 1 2) |> Fixtures.sameRequests [ removeRequest 2 "s1" [ "c1", "c2" ], Api.boardRequest "page-1" 1 Nothing ]
                                ]
                                ()
                        )
        , describe "takes back nothing on the cards the remove took"
            (List.map
                (\( name, before, after ) ->
                    test name <|
                        \_ ->
                            loadedWith (Just "c2") [ s1, s2 ]
                                |> steps before
                                    (\m -> Main.requestsFor (apply after m) Main.UndoKeyed |> Expect.equal [])
                )
                [ ( "with the board's undo card, the remove out", remove "s1", [] )
                , ( "with the board's undo card, the remove taken", remove "s1", [ taken 1 5 ] )
                , ( "after a pick on one of them that docket took"
                  , Say (Main.AnswerPressed "c2" "9090") :: Say (taken 1 2) :: remove "s1"
                  , [ taken 2 5 ]
                  )
                , ( "after a pick on one of them still out"
                  , Say (Main.AnswerPressed "c2" "9090") :: remove "s1"
                  , [ taken 1 2, taken 2 5 ]
                  )
                ]
            )
        , test "leaves a Send of the removed session's answers in the queue" <|
            \_ ->
                start
                    |> steps (Say (Main.AnswerPressed "c5" "9090") :: Say (Main.SendPressed "s1") :: remove "s1" ++ [ Say Main.UndoKeyed ])
                        (\m ->
                            Main.requestsFor m (taken 1 2)
                                |> Expect.equal [ Api.sendRequest "page-1" "page-1:2" "s1", Api.boardRequest "page-1" 1 Nothing ]
                        )
        , test "takes back nothing on the removed cards while another stack's Send is out" <|
            \_ ->
                loadedWith (Just "c2") [ s1, { s2 | cards = [ cardWith Board.Answered "c5" ] } ]
                    |> steps (Say (Main.SendPressed "s2") :: remove "s1" ++ [ Say Main.UndoKeyed, Say (taken 1 2) ])
                        (\m ->
                            Main.requestsFor m (taken 2 3)
                                |> Expect.equal [ Api.boardRequest "page-1" 1 Nothing ]
                        )
        , test "still takes back an earlier pick on another stack" <|
            \_ ->
                start
                    |> steps (Say (Main.AnswerPressed "c5" "9090") :: Say (taken 1 2) :: remove "s1" ++ [ Say (taken 2 5) ])
                        (\m ->
                            Main.requestsFor m Main.UndoKeyed
                                |> Expect.equal [ Api.undoRequest "page-1" "page-1:3" "c5" ]
                        )
        , test "still takes back the board's undo card of another stack" <|
            \_ ->
                loadedWith (Just "c5") [ s1, s2 ]
                    |> steps (remove "s1" ++ [ Say (taken 1 5) ])
                        (\m ->
                            Main.requestsFor m Main.UndoKeyed
                                |> Expect.equal [ Api.undoRequest "page-1" "page-1:2" "c5" ]
                        )
        ]


codecs : Test
codecs =
    describe "a report"
        [ describe "round trips the messages of the press and its answers"
            (List.map
                (\( name, before, step ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps before
                                    (withMsg step
                                        (\msg _ ->
                                            Decode.decodeValue Main.msgDecoder (Main.encodeMsg msg)
                                                |> Expect.equal (Ok msg)
                                        )
                                    )
                )
                [ ( "Remove", [], Click "s1" "Remove" )
                , ( "Yes", [ Click "s1" "Remove" ], Click "s1" "Yes" )
                , ( "No", [ Click "s1" "Remove" ], Click "s1" "No" )
                ]
            )
        , test "round trips a changes reply that says a session was removed" <|
            \_ ->
                let
                    msg : Main.Msg
                    msg =
                        removedReply 2 "s1"
                in
                Decode.decodeValue Main.msgDecoder (Main.encodeMsg msg)
                    |> Result.map (\read -> apply [ read ] start)
                    |> Result.map (stacks "s1" 0)
                    |> Result.withDefault (Expect.fail "the message does not decode")
        , describe "keeps the state in its model"
            (List.map
                (\( name, saved, want ) ->
                    test name <|
                        \_ ->
                            start
                                |> steps saved
                                    (\m ->
                                        Main.encodeModel m
                                            |> Decode.decodeValue Main.modelDecoder
                                            |> Result.map want
                                            |> Result.withDefault (Expect.fail "the saved model does not decode")
                                    )
                )
                [ ( "the open question", [ Click "s1" "Remove" ], questionIn "s1" )
                , ( "a remove not yet sent", remove "s1", pendingLine "s1" )
                , ( "a remove docket took", remove "s1" ++ [ Say (taken 1 5) ], takenLine "s1" )
                , ( "a refused remove, over a board at the seq of the refusal", remove "s1" ++ [ Say (unknown 1) ], apply [ redrawn ] >> refusedLine "s1" )
                ]
            )
        , test "restored with a refused remove keeps the line past the owner's next change" <|
            \_ ->
                restored (remove "s1" ++ [ Say (Main.ChangeReplied "page-0:1" (Sync.Refused "unknown session s1")) ])
                    (steps [ Say (Main.AnswerPressed "c5" "9090") ] (refusedLine "s1"))
        , describe "restored with a remove not yet sent"
            [ test "shows the line and never sends it" <|
                \_ ->
                    restored (remove "s1")
                        (Expect.all
                            [ pendingLine "s1"
                            , \m -> Main.requestsFor m Main.RetryTicked |> Expect.equal []
                            ]
                        )
            , test "drops it at the owner's next remove, which is sent" <|
                \_ ->
                    restored (remove "s1")
                        (steps [ Click "s2" "Remove" ]
                            (withMsg (Click "s2" "Yes")
                                (\msg m ->
                                    Expect.all
                                        [ \_ -> Main.requestsFor m msg |> Fixtures.sameRequests [ removeRequest 1 "s2" [ "c5" ] ]
                                        , \_ -> stacks "s1" 1 (apply [ msg ] m)
                                        , \_ -> removedLines 1 (apply [ msg ] m)
                                        ]
                                        ()
                                )
                            )
                        )
            ]
        , describe "from before names were kept calls the session by its id"
            (List.map
                (\( name, saved, check ) ->
                    test name <|
                        \_ -> check saved
                )
                [ ( "restored with a remove not yet sent"
                  , remove "s1"
                  , \saved -> restoredOlder saved (pendingLine "s1")
                  )
                , ( "restored with a refused remove"
                  , remove "s1" ++ [ Say (Main.ChangeReplied "page-0:1" (Sync.Refused "unknown session s1")) ]
                  , \saved -> restoredOlder saved (refusedLine "s1")
                  )
                , ( "reloaded with a remove not yet sent in storage"
                  , remove "s1"
                  , \saved -> reloadedOlder saved (steps [ Say (whole 1 [ s2 ]) ] (pendingLine "s1"))
                  )
                ]
            )
        ]



-- STEPS


{-| A message the page gets, or a press of the button with this label on a
session's stack.
-}
type Step
    = Say Main.Msg
    | Click String String


remove : String -> List Step
remove session =
    [ Click session "Remove", Click session "Yes" ]


msgOf : Step -> Main.Model -> Result String Main.Msg
msgOf step model =
    case step of
        Say msg ->
            Ok msg

        Click session label ->
            view model
                |> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]
                |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText label ] ]
                |> Event.simulate Event.click
                |> Event.toResult


withMsg : Step -> (Main.Msg -> Main.Model -> Expectation) -> Main.Model -> Expectation
withMsg step want model =
    case msgOf step model of
        Ok msg ->
            want msg model

        Err why ->
            Expect.fail why


{-| Takes the steps in turn: the page they leave and what they left in storage,
or why a button was not there.
-}
run : List Step -> Main.Model -> Result String ( Main.Model, List Encode.Value )
run list model =
    let
        take : Step -> ( Main.Model, List Encode.Value ) -> Result String ( Main.Model, List Encode.Value )
        take step ( m, held ) =
            msgOf step m
                |> Result.map (\msg -> ( apply [ msg ] m, List.foldl Fixtures.storageWrite held (Main.unsentWritesFor m msg) ))
    in
    List.foldl (\step -> Result.andThen (take step)) (Ok ( model, [] )) list


{-| Checks the page the steps leave; fails at a button that is not there.
-}
steps : List Step -> (Main.Model -> Expectation) -> Main.Model -> Expectation
steps list want model =
    case run list model of
        Ok ( after, _ ) ->
            want after

        Err why ->
            Expect.fail why


{-| A page loaded anew, finding what these steps left in storage.
-}
reloaded : List Step -> (Main.Model -> Expectation) -> Main.Model -> Expectation
reloaded =
    reloadedThrough (Encode.encode 0)


{-| As reloaded, the storage as a page from before names wrote it.
-}
reloadedOlder : List Step -> (Main.Model -> Expectation) -> Expectation
reloadedOlder list want =
    reloadedThrough beforeNames list want start


reloadedThrough : (Encode.Value -> String) -> List Step -> (Main.Model -> Expectation) -> Main.Model -> Expectation
reloadedThrough written list want model =
    case run list model of
        Ok ( _, held ) ->
            Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (written (Encode.list identity held)), touch = False, connection = Fixtures.connection }
                |> Tuple.first
                |> want

        Err why ->
            Expect.fail why


{-| A page that restored the report another page filed after these steps.
-}
restored : List Step -> (Main.Model -> Expectation) -> Expectation
restored list want =
    steps list (restoring want) { start | page = "page-0" }


{-| As restored, the report as a page from before names saved it.
-}
restoredOlder : List Step -> (Main.Model -> Expectation) -> Expectation
restoredOlder list want =
    steps list
        (\saved ->
            case Decode.decodeString Main.modelDecoder (beforeNames (Main.encodeModel saved)) of
                Ok older ->
                    restoring want older

                Err why ->
                    Expect.fail (Decode.errorToString why)
        )
        { start | page = "page-0" }


restoring : (Main.Model -> Expectation) -> Main.Model -> Expectation
restoring want saved =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]
        |> want


{-| The JSON as written before a remove of s1, or its refusal, held a name.
-}
beforeNames : Encode.Value -> String
beforeNames =
    Encode.encode 0 >> String.replace "\"name\":\"s1\"," ""


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs



-- THE BOARD


s1 : Board.Session
s1 =
    Fixtures.session [ card "c1", cardWith Board.Answered "c2" ]


s2 : Board.Session
s2 =
    { s1 | session = "s2", cards = [ card "c5" ] }


s3 : Board.Session
s3 =
    { s1 | session = "s3", cards = [ card "c6" ] }


{-| s1 after it posted c3, on a board that has not seen its remove.
-}
withNewCard : Board.Session
withNewCard =
    { s1 | cards = s1.cards ++ [ card "c3" ] }


{-| s1 after its remove named c1 and c2 and it posted c3.
-}
withNewCardOnly : Board.Session
withNewCardOnly =
    { s1 | cards = [ cardWith Board.Withdrawn "c1", cardWith Board.Withdrawn "c2", card "c3" ] }


card : String -> Board.Card
card cardId =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = cardId }


cardWith : Board.Status -> String -> Board.Card
cardWith status cardId =
    let
        base : Board.Card
        base =
            card cardId
    in
    { base
        | status = status
        , answer =
            if status == Board.Answered then
                "8080"

            else
                ""
    }


boardOf : Int -> Maybe String -> List Board.Session -> Board.Board
boardOf seq undo sessions =
    { notifications = Nothing, undo = undo, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }


whole : Int -> List Board.Session -> Main.Msg
whole seq sessions =
    Main.BoardLoaded Nothing (Ok (boardOf seq Nothing sessions))


{-| A whole board with docket's ETag, spelled from one letter.
-}
wholeTagged : String -> Int -> List Board.Session -> Main.Msg
wholeTagged tag seq sessions =
    Main.BoardLoaded (Just ("\"" ++ tag ++ "\"")) (Ok (boardOf seq Nothing sessions))


changed : Int -> List Board.Session -> Main.Msg
changed seq sessions =
    Main.BoardChanged Nothing (boardOf seq Nothing sessions)


{-| Docket's changes reply for a session removed since the page's seq, read from
the JSON it serves.
-}
removedReply : Int -> String -> Main.Msg
removedReply seq session =
    ("{\"seq\":" ++ String.fromInt seq ++ ",\"sessions\":[{\"session\":\"" ++ session ++ "\",\"project\":\"/work/p\",\"cards\":[],\"removed\":true}]}")
        |> Decode.decodeString Board.decoder
        |> Result.map (Main.BoardChanged Nothing)
        |> Result.withDefault Main.BoardUnchanged


{-| A whole board at the page's first seq that the page draws again, as its home
folder differs.
-}
redrawn : Main.Msg
redrawn =
    let
        board : Board.Board
        board =
            boardOf 1 Nothing [ s1, s2 ]
    in
    Main.BoardLoaded Nothing (Ok { board | home = "/home/ba" })


loadedWith : Maybe String -> List Board.Session -> Main.Model
loadedWith undo sessions =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 undo sessions)) ] Fixtures.fresh


loaded : List Board.Session -> Main.Model
loaded =
    loadedWith Nothing


start : Main.Model
start =
    loaded [ s1, s2 ]


{-| The start page, with a unit under s1 that is blocked on the owner.
-}
unitUnderS1 : Main.Model
unitUnderS1 =
    let
        board : Board.Board
        board =
            boardOf 1 Nothing [ s1, s2 ]

        blocked : Board.Unit
        blocked =
            { unit = "dk-1"
            , project = "/work/p"
            , title = "A title"
            , standing = "blocked"
            , step = "a step"
            , waitingOn = "human"
            , until = ""
            , why = "a why"
            , stopped = False
            , branch = ""
            , land = ""
            , leftovers = []
            , session = "s1"
            , sessionName = ""
            , progress = Nothing
            }
    in
    apply [ Main.BoardLoaded Nothing (Ok { board | units = [ blocked ] }) ] Fixtures.fresh


tabReads : String -> Main.Model -> Expectation
tabReads name =
    view >> Query.find [ dataPiece "tabs" ] >> Query.has [ Selector.exactText name ]



-- REPLIES AND REQUESTS


changeId : Int -> String
changeId n =
    "page-1:" ++ String.fromInt n


bodyNaming : List String -> Encode.Value
bodyNaming cards =
    Encode.object [ ( "cards", Encode.list Encode.string cards ) ]


removeRequest : Int -> String -> List String -> Api.Request
removeRequest n session cards =
    { method = "POST"
    , url = "/api/sessions/" ++ session ++ "/remove"
    , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", changeId n ) ]
    , body = Just (bodyNaming cards)
    , timeout = Just 10000
    }


taken : Int -> Int -> Main.Msg
taken n seq =
    Main.ChangeReplied (changeId n) (Sync.Landed seq)


failed : Int -> Main.Msg
failed n =
    Main.ChangeReplied (changeId n) Sync.Failed


replied : Int -> Int -> String -> Main.Msg
replied n status why =
    Main.ChangeReplied (changeId n)
        (Api.changeResult
            (Http.BadStatus_ { url = "", statusCode = status, statusText = "", headers = Dict.empty }
                (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))
            )
        )


unknown : Int -> Main.Msg
unknown n =
    replied n 404 "unknown session s1"


key : String -> Main.Model -> Result Decode.Error Main.Msg
key =
    pressed False


shifted : String -> Main.Model -> Result Decode.Error Main.Msg
shifted =
    pressed True


pressed : Bool -> String -> Main.Model -> Result Decode.Error Main.Msg
pressed shift name model =
    Decode.decodeValue (Main.cardKeyDecoder model)
        (Encode.object
            [ ( "key", Encode.string name )
            , ( "ctrlKey", Encode.bool False )
            , ( "altKey", Encode.bool False )
            , ( "metaKey", Encode.bool False )
            , ( "shiftKey", Encode.bool shift )
            , ( "repeat", Encode.bool False )
            , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
            ]
        )



-- THE VIEW


view : Main.Model -> Query.Single Main.Msg
view model =
    Main.view model |> Query.fromHtml


stacks : String -> Int -> Main.Model -> Expectation
stacks session want =
    view
        >> Query.findAll [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]
        >> Query.count (Expect.equal want)


questions : Int -> Main.Model -> Expectation
questions want =
    view >> Query.findAll [ dataPart "remove-question" ] >> Query.count (Expect.equal want)


{-| The session's stack asks about removing it, with Yes and No.
-}
questionIn : String -> Main.Model -> Expectation
questionIn session =
    view
        >> Query.find [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]
        >> Query.find [ dataPart "remove-question" ]
        >> Expect.all
            [ Query.has [ Selector.exactText ("Remove " ++ session ++ " from the docket?") ]
            , Query.findAll [ Selector.tag "button", Selector.containing [ Selector.exactText "Yes" ] ] >> Query.count (Expect.equal 1)
            , Query.findAll [ Selector.tag "button", Selector.containing [ Selector.exactText "No" ] ] >> Query.count (Expect.equal 1)
            ]


removedLines : Int -> Main.Model -> Expectation
removedLines want =
    view >> Query.findAll [ dataPart "removed" ] >> Query.count (Expect.equal want)


lineOf : String -> Main.Model -> Query.Single Main.Msg
lineOf session =
    view >> Query.find [ dataPart "removed", Selector.containing [ Selector.exactText ("Removed " ++ session) ] ]


{-| The line in the stack's place, its remove not yet taken.
-}
pendingLine : String -> Main.Model -> Expectation
pendingLine session =
    Expect.all
        [ stacks session 0
        , lineOf session >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
        , lineOf session >> Query.hasNot [ dataPart "refused" ]
        ]


takenLine : String -> Main.Model -> Expectation
takenLine session =
    Expect.all
        [ stacks session 0
        , lineOf session >> Query.has [ Selector.exactText ("Removed " ++ session) ]
        , lineOf session >> Query.hasNot [ dataPart "unsent" ]
        , lineOf session >> Query.hasNot [ dataPart "refused" ]
        ]


{-| The line in the stack's place, its remove refused as unknown.
-}
refusedLine : String -> Main.Model -> Expectation
refusedLine session =
    Expect.all
        [ lineOf session >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText ("Not sent: unknown session " ++ session) ]
        , lineOf session >> Query.hasNot [ dataPart "unsent" ]
        ]


{-| s1's stack is back with these cards and none of those, and no line.
-}
backWith : List String -> List String -> Main.Model -> Expectation
backWith shown gone model =
    Expect.all
        (stacks "s1" 1
            :: removedLines 0
            :: List.map (\id -> view >> Query.findAll [ Selector.id ("card-" ++ id) ] >> Query.count (Expect.equal 1)) shown
            ++ List.map (\id -> view >> Query.findAll [ Selector.id ("card-" ++ id) ] >> Query.count (Expect.equal 0)) gone
        )
        model


lanes : Int -> Main.Model -> Expectation
lanes want =
    view >> Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal want)


laneNamed : Int -> String -> Main.Model -> Expectation
laneNamed index project =
    view
        >> Query.findAll [ dataPiece "board" ]
        >> Query.index index
        >> Query.find [ dataPart "project" ]
        >> Query.has [ Selector.exactText project ]


type Entry
    = Stack String
    | Removed String


{-| What the lane holds, top to bottom.
-}
laneReads : Int -> List Entry -> Main.Model -> Expectation
laneReads index entries =
    let
        entry : Int -> Entry -> Query.Single Main.Msg -> Expectation
        entry at want =
            Query.children []
                >> Query.index at
                >> Query.has
                    (case want of
                        Stack session ->
                            [ dataPiece "stack", Selector.containing [ Selector.exactText session ] ]

                        Removed session ->
                            [ Selector.exactText ("Removed " ++ session) ]
                    )
    in
    view
        >> Query.findAll [ dataPiece "board" ]
        >> Query.index index
        >> Query.find [ Selector.class "board-stacks" ]
        >> Expect.all
            ((Query.children [] >> Query.count (Expect.equal (List.length entries)))
                :: List.indexedMap entry entries
            )


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)
