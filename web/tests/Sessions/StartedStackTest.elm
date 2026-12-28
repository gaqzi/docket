module Sessions.StartedStackTest exposing (suite)

{-| What a stack says of the start of its session.
-}

import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Kit.RichText as RichText
import Page.Page as Page
import Sessions.StartFixtures exposing (prompt, start)
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, id, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)


suite : Test
suite =
    describe "StartedStack"
        [ linkedSessions
        ]


linkedSessions : Test
linkedSessions =
    describe "a session docket started"
        [ test "that the scheduler started is headed started by the scheduler for its bead, in place of started by docket" <|
            \_ ->
                let
                    base : Snapshot.Session
                    base =
                        linked [ Fixtures.card ]
                in
                loaded [ { base | scheduledFor = Just "al-e" } ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by the scheduler for al-e" ]
                        , Query.hasNot [ text "started by docket" ]
                        ]
        , test "keeps its heading over its cards once it asks" <|
            \_ ->
                loaded [ linked [ Fixtures.card ] ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ exactText "started by docket" ]
                        , Query.has [ exactText prompt ]
                        , Query.has [ id "card-c1" ]
                        ]
        , test "no other session says it was started by docket" <|
            \_ ->
                viewing start
                    |> Query.hasNot [ text "started by docket" ]
        , test "that is landing says so beside started by docket" <|
            \_ ->
                loaded [ landing [ Fixtures.card ] ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Expect.all
                        [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                        , Query.find [ dataPart "landing" ] >> Query.has [ exactText "landing" ]
                        ]
        , test "with a land note shows it word for word where it says landing" <|
            \_ ->
                loaded [ noted "restart failed: rex could not open the tab: no window" ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Query.find [ dataPart "landing" ]
                    |> Query.has [ exactText "restart failed: rex could not open the tab: no window" ]
        , test "that is not landing does not say it is" <|
            \_ ->
                loaded [ linked [ Fixtures.card ] ]
                    |> viewing
                    |> Query.findAll [ dataPart "landing" ]
                    |> Query.count (Expect.equal 0)
        , test "that is waiting is flagged on its stack, under started by docket" <|
            \_ ->
                let
                    base : Snapshot.Session
                    base =
                        linked [ Fixtures.card ]
                in
                loaded [ { base | waiting = Just { waitingFor = "permission prompt", message = "I'll run the migration now.", messageDoc = RichText.fromText "I'll run the migration now." } } ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "waiting" ] >> Query.count (Expect.equal 1)
                        , Query.children [] >> Query.index 1 >> Query.has [ dataPart "started" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ dataPart "waiting" ]
                        ]
        ]



-- PAGES AND MESSAGES


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }


loaded : List Snapshot.Session -> Page.Model
loaded sessions =
    apply [ TestPage.boardLoaded (boardOf 1 sessions) ] TestPage.fresh


linked : List Snapshot.Card -> Snapshot.Session
linked cards =
    { emptySession | session = "s2", project = "/work/docket", cards = cards, firstPrompt = Just prompt, landing = False }


landing : List Snapshot.Card -> Snapshot.Session
landing cards =
    let
        session : Snapshot.Session
        session =
            linked cards
    in
    { session | landing = True }


noted : String -> Snapshot.Session
noted note =
    let
        session : Snapshot.Session
        session =
            linked [ Fixtures.card ]
    in
    { session | landNote = Just note }
