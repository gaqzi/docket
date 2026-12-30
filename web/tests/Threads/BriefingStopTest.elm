module Threads.BriefingStopTest exposing (suite)

{-| The keys and a Send stop on a briefing: what is marked active, and what the
keys do from it.

The page: the stack "checkout" with the threads c1 and c2 of one call and c3 of
another, and under it the stack "search" with c4.

-}

import Dict
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard, emptyDetail, emptySession)
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Kit.Scroll as Scroll
import Main
import Page.Page as Page
import Page.PageKeys as PageKeys
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (containing, exactText, id, tag)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece, dataPlace, openAttribute)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (decodedFrom, keycapOf)


suite : Test
suite =
    describe "the keys and a briefing"
        [ test "a source whose briefing is empty is no stop" <|
            \_ ->
                shows 1 [ unbriefed provider, unbriefed form ] search
                    |> press "j"
                    |> onThread "Which provider?"
        , describe "the keys go through briefings and threads"
            (List.map walkRow
                [ { name = "the first key lands on the briefing, and no thread is active", keys = [ "j" ], want = onBriefing "Cards are next." }
                , { name = "on to the first thread", keys = [ "j", "j" ], want = onThread "Which provider?" }
                , { name = "back to the briefing", keys = [ "j", "j", "k" ], want = onBriefing "Cards are next." }
                , { name = "on to the next briefing in the stack", keys = [ "j", "j", "j", "j" ], want = onBriefing "Receipts are next." }
                , { name = "an answer moves on to the next briefing", keys = [ "j", "j", "j", "a" ], want = onBriefing "Receipts are next." }
                , { name = "l goes on to the next stack's first briefing", keys = [ "j", "j", "j", "l" ], want = onBriefing "Search is next." }
                , { name = "h goes to the first briefing of the stack above", keys = [ "j", "l", "j", "h" ], want = onBriefing "Cards are next." }
                , { name = "k on a stack's first briefing stays", keys = [ "j", "k" ], want = onBriefing "Cards are next." }
                , { name = "j on a stack's last thread stays", keys = [ "j", "j", "j", "j", "j", "j" ], want = onThread "Which mail service?" }
                , { name = "u takes back an answer and goes to its thread", keys = [ "j", "j", "j", "a", "u" ], want = onThread "Keep the form?" }
                ]
            )
        , describe "a key for a thread does nothing on a briefing"
            (List.map
                (\key ->
                    test key <|
                        \_ ->
                            board
                                |> press "j"
                                |> keyed key
                                |> Expect.err
                )
                [ "a", "A", "D", "t", "p" ]
            )
        , describe "with the first thread no longer open, each key starts at the next thread, which is not the top one"
            (List.concatMap
                (\( name, status ) ->
                    List.map
                        (\key ->
                            test (key ++ ", " ++ name) <|
                                \_ ->
                                    shows 1 [ { provider | status = status, answer = "yes" }, form, mail ] search
                                        |> press key
                                        |> onThread "Keep the form?"
                        )
                        [ "j", "k", "h", "l" ]
                )
                [ ( "answered", Answered ), ( "parked", Later ) ]
            )
        , describe "Shift+S from a briefing sends the answers of that briefing's stack"
            (List.map
                (\( name, keys, session ) ->
                    test name <|
                        \_ ->
                            List.foldl press board keys
                                |> changed 2 [ answeredCard provider, form, mail ] [ answeredCard index ]
                                |> keyed "S"
                                |> Expect.equal (Ok (Page.ThreadsMsg (Threads.SendKeyed session)))
                )
                [ ( "the first stack's", [ "j" ], "checkout" )
                , ( "a later stack's", [ "j", "l" ], "search" )
                ]
            )
        , describe "after a Send the owner is"
            (List.map sendRow
                [ { name = "on the next stack's briefing", before = ( [ provider ], [ index, language ] ), keys = [ "j", "j" ], after = ( [ answeredCard provider ], [ index, language ] ), sent = "checkout", want = onBriefing "Search is next." }
                , { name = "on the thread where they left off, under a parked one", before = ( [ answeredCard provider ], [ parked index, language ] ), keys = [ "j", "h", "j" ], after = ( [ answeredCard provider ], [ parked index, language ] ), sent = "checkout", want = onThread "Which language?" }
                , { name = "still on a briefing in another stack, though its threads are all answered", before = ( [ provider ], [ index, language ] ), keys = [ "j", "l" ], after = ( [ answeredCard provider ], [ answeredCard index, answeredCard language ] ), sent = "checkout", want = onBriefing "Search is next." }
                , { name = "still on a briefing when another stack is sent", before = ( checkout, search ), keys = [ "j" ], after = ( checkout, [ answeredCard index ] ), sent = "search", want = onBriefing "Cards are next." }
                , { name = "still on a briefing of the sent stack while a thread under it is open", before = ( checkout, search ), keys = [ "j" ], after = ( [ answeredCard provider, form, mail ], search ), sent = "checkout", want = onBriefing "Cards are next." }
                , { name = "on the next thread of a set they have begun", before = ( [ provider, form ], search ), keys = [ "j", "j" ], after = ( [ answeredCard provider, form ], search ), sent = "checkout", want = onThread "Keep the form?" }
                , { name = "on from a briefing with only answered and parked threads under it", before = ( checkout, search ), keys = [ "j" ], after = ( [ answeredCard provider, parked form, mail ], search ), sent = "checkout", want = onBriefing "Receipts are next." }
                , { name = "still on a briefing whose open thread is under its repeated first line", before = ( cardsDrawnTwice, [] ), keys = [ "j" ], after = ( List.map answeredIfProvider cardsDrawnTwice, [] ), sent = "checkout", want = onBriefing "Cards are next." }
                , { name = "nowhere with no open thread left", before = ( [ provider ], [ index ] ), keys = [ "j" ], after = ( [ answeredCard provider ], [ parked index ] ), sent = "checkout", want = nothingActive }
                ]
            )
        , test "the page glides to the briefing a Send goes to, and again once the sent threads have left" <|
            \_ ->
                let
                    onSent : Page.Model
                    onSent =
                        shows 1 [ answeredCard provider ] search |> apply [ Page.ThreadsMsg (Threads.CardFocused "c1") ]

                    sendKeyed : Page.Msg
                    sendKeyed =
                        Page.ThreadsMsg (Threads.SendKeyed "checkout")
                in
                ( TestPage.scrollsOf sendKeyed onSent
                , TestPage.scrollsOf (TestPage.boardLoaded (snapshotOf 2 [ { provider | status = Sent } ] search)) (apply [ sendKeyed ] onSent)
                )
                    |> Expect.equal
                        ( [ ( Scroll.Briefing "briefing-search-c4", Scroll.Glide ) ]
                        , [ ( Scroll.Briefing "briefing-search-c4", Scroll.Glide ) ]
                        )
        , test "the stack of an active briefing is marked active, its Send shows its key, and no thread shows keys or Start here" <|
            \_ ->
                board
                    |> press "j"
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPart "active-label" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataPart "active-label", keycapOf "S-s" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.each (Query.hasNot [ dataPiece "keycap" ])
                        , Query.findAll [ dataPiece "card", dataPlace "none" ] >> Query.count (Expect.equal 4)
                        ]
        , test "the briefing stays active when a thread under it goes and another stays" <|
            \_ ->
                board
                    |> press "j"
                    |> changed 2 [ { provider | status = Sent }, form, mail ] search
                    |> onBriefing "Cards are next."
        , describe "nothing is active once no thread is left under the briefing"
            (List.map
                (\( name, gone ) ->
                    test name <|
                        \_ ->
                            let
                                after : Page.Model
                                after =
                                    board |> press "j" |> gone
                            in
                            after
                                |> Expect.all
                                    [ viewing >> Query.findAll [ dataPlace "focused" ] >> Query.count (Expect.equal 0)
                                    , viewing >> Query.findAll [ dataPlace "start here" ] >> Query.count (Expect.equal 1)
                                    , .lost >> Expect.equal Nothing
                                    ]
                )
                [ ( "its threads are sent", changed 2 [ { provider | status = Sent }, { form | status = Sent }, mail ] search )
                , ( "its session is gone from the board", apply [ TestPage.boardLoaded (boardOfSessions 2 [ searching search ]) ] )
                , ( "the owner removes its session", clicked "checkout" "Remove" >> clicked "checkout" "Yes" )
                ]
            )
        , test "pressing a thread makes it active in place of a briefing" <|
            \_ ->
                board
                    |> press "j"
                    |> apply [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                    |> onThread "Keep the form?"
        , describe "a briefing is a stop where it is drawn whole, and not where its first line is repeated"
            (List.map walkAgainRow
                [ { name = "over a follow-up that repeats an earlier briefing", cards = cardsDrawnTwice, keys = [ "j", "j", "j", "j", "j" ], want = onThread "Which form again?" }
                , { name = "over the threads after a follow-up with a briefing of its own", cards = cardsAroundFollowUp, keys = [ "j", "j", "j", "j", "j" ], want = onThread "Keep the form?" }
                , { name = "marking the whole one only", cards = cardsDrawnTwice, keys = [ "j" ], want = onBriefing "Cards are next." }
                ]
            )
        , describe "on an open page, a repeated briefing with another set between is drawn whole at the end, and a stop"
            (List.map
                (\( name, follows ) ->
                    test name <|
                        \_ ->
                            let
                                before : List Snapshot.Card
                                before =
                                    [ longBriefed provider, briefed "card-payments" "Prices are next." "c2" "Which price?" ]

                                again : Snapshot.Card
                                again =
                                    longBriefed (briefed "card-payments" "Cards are next." "c5" "Which form again?")

                                onIt : Page.Model
                                onIt =
                                    shows 1 before []
                                        |> changed 2 (before ++ [ { again | follows = follows } ]) []
                                        |> (\page -> List.foldl press page [ "j", "j", "j", "j", "j" ])
                            in
                            ( onIt, press "j" onIt )
                                |> Expect.all
                                    [ Tuple.first >> onBriefing "Cards are next."
                                    , Tuple.first >> viewing >> Query.find [ dataPart "briefing", dataPlace "focused" ] >> Query.has [ dataPart "rest" ]
                                    , Tuple.second >> onThread "Which form again?"
                                    ]
                )
                [ ( "over new asks", Nothing )
                , ( "over a follow-up", Just { card = "c1", question = "Which provider?", answer = "" } )
                ]
            )
        , test "a folded briefing is a stop, and stays folded" <|
            \_ ->
                shows 1 [ longBriefed provider ] []
                    |> foldFirst
                    |> press "j"
                    |> Expect.all
                        [ onBriefing "Cards are next."
                        , viewing >> Query.find [ dataPart "briefing" ] >> Query.hasNot [ openAttribute ]
                        ]
        , test "a page saved before sets were kept stops on each briefing of a source" <|
            \_ ->
                shows 1 [ topical "cart" provider, briefed "card-payments" "Cards are next." "c3" "Which mail service?" ] []
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map
                        (Dict.insert "layout" layoutWithoutSets
                            >> Encode.dict identity identity
                        )
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (\page -> List.foldl press page [ "j", "j", "j" ] |> onBriefing "Cards are next.")
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        , test "a report made with a briefing active opens with it active, also when its first thread was sent before" <|
            \_ ->
                board
                    |> press "j"
                    |> changed 2 [ { provider | status = Sent }, form, mail ] search
                    |> decodedFrom
                    |> onBriefing "Cards are next."
        , test "a key jumps the page to the briefing, which is an element of the page" <|
            \_ ->
                board
                    |> Expect.all
                        [ scrolledBy "j" >> Expect.equal [ ( Scroll.Briefing "briefing-checkout-c1", Scroll.Jump ) ]
                        , press "j" >> viewing >> Query.find [ id "briefing-checkout-c1" ] >> Query.has [ exactText "Cards are next." ]
                        ]
        , test "an answer that moves on to a briefing glides to it" <|
            \_ ->
                List.foldl press board [ "j", "j", "j" ]
                    |> scrolledBy "a"
                    |> Expect.equal [ ( Scroll.Briefing "briefing-checkout-c3", Scroll.Glide ) ]
        , describe "a glide measured for a briefing"
            (List.map
                (\( name, keys, sent ) ->
                    test name <|
                        \_ ->
                            List.foldl press board keys
                                |> Main.update (Page.ThreadsMsg (Threads.GlideMeasured "briefing-checkout-c3" (Just 412)))
                                |> Tuple.second
                                |> (/=) Cmd.none
                                |> Expect.equal sent
                )
                [ ( "is sent to the browser while the owner is on it", [ "j", "j", "j", "a" ], True )
                , ( "is not sent once the owner has left it", [ "j", "j", "j", "a", "j" ], False )
                ]
            )
        ]


scrolledBy : String -> Page.Model -> List ( Scroll.Target, Scroll.Motion )
scrolledBy key model =
    case keyed key model of
        Ok msg ->
            TestPage.scrollsOf msg model

        Err _ ->
            []


type alias SendRow =
    { name : String
    , before : ( List Snapshot.Card, List Snapshot.Card )
    , keys : List String
    , after : ( List Snapshot.Card, List Snapshot.Card )
    , sent : String
    , want : Page.Model -> Expectation
    }


{-| The keys on the page as it was before, the answers as after, then a click on
the Send of the stack sent.
-}
sendRow : SendRow -> Test
sendRow row =
    test row.name <|
        \_ ->
            List.foldl press (shows 1 (Tuple.first row.before) (Tuple.second row.before)) row.keys
                |> changed 2 (Tuple.first row.after) (Tuple.second row.after)
                |> apply [ Page.ThreadsMsg (Threads.SendPressed row.sent) ]
                |> row.want


nothingActive : Page.Model -> Expectation
nothingActive =
    viewing
        >> Expect.all
            [ Query.findAll [ dataPlace "focused" ] >> Query.count (Expect.equal 0)
            , Query.findAll [ dataPart "active-label" ] >> Query.count (Expect.equal 0)
            ]


answeredCard : Snapshot.Card -> Snapshot.Card
answeredCard card =
    { card | status = Answered, answer = "yes" }


parked : Snapshot.Card -> Snapshot.Card
parked card =
    { card | status = Later }


answeredIfProvider : Snapshot.Card -> Snapshot.Card
answeredIfProvider card =
    if card.id == provider.id then
        answeredCard card

    else
        card


{-| A follow-up of the first set's words under the thread of another set, which
draws the first set's briefing again.
-}
cardsDrawnTwice : List Snapshot.Card
cardsDrawnTwice =
    let
        followUp : Snapshot.Card
        followUp =
            briefed "card-payments" "Cards are next." "c5" "Which form again?"
    in
    [ provider
    , briefed "card-payments" "Prices are next." "c2" "Which price?"
    , { followUp | follows = Just { card = "c2", question = "Which price?", answer = "" } }
    ]


walkRow : { name : String, keys : List String, want : Page.Model -> Expectation } -> Test
walkRow row =
    test row.name <|
        \_ ->
            List.foldl press board row.keys |> row.want


walkAgainRow : { name : String, cards : List Snapshot.Card, keys : List String, want : Page.Model -> Expectation } -> Test
walkAgainRow row =
    test row.name <|
        \_ ->
            shows 1 row.cards []
                |> (\page -> List.foldl press page row.keys)
                |> row.want


{-| The page after a click on the button with this label on the session's stack.
-}
clicked : String -> String -> Page.Model -> Page.Model
clicked session label model =
    viewing model
        |> Query.find [ dataPiece "stack", containing [ exactText session ] ]
        |> Query.find [ tag "button", containing [ exactText label ] ]
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


foldFirst : Page.Model -> Page.Model
foldFirst model =
    viewing model
        |> Query.findAll [ dataPart "briefing" ]
        |> Query.first
        |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool False ) ] ) ]))
        |> Event.toResult
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


longBriefed : Snapshot.Card -> Snapshot.Card
longBriefed card =
    let
        briefing : String
        briefing =
            card.briefing ++ "\nOne decision is left."
    in
    { card | briefing = briefing, briefingDoc = RichText.fromText briefing }


topical : String -> Snapshot.Card -> Snapshot.Card
topical topic card =
    { card | topic = topic }


{-| The order of "checkout" as a page saved before sets were kept holds it: one
source under a topic and under none.
-}
layoutWithoutSets : Encode.Value
layoutWithoutSets =
    """[{"project":"/work/p","stacks":[{"session":"checkout","groups":[{"source":"card-payments","ids":["c1"]},{"source":"card-payments","ids":["c3"]}]}]}]"""
        |> Decode.decodeString Decode.value
        |> Result.withDefault Encode.null


{-| Two asks of one call, the first with a follow-up that has a briefing of its
own.
-}
cardsAroundFollowUp : List Snapshot.Card
cardsAroundFollowUp =
    let
        followUp : Snapshot.Card
        followUp =
            briefed "card-payments" "Prices are next." "c5" "Which price?"
    in
    [ provider, form, { followUp | follows = Just { card = "c1", question = "Which provider?", answer = "" } } ]


unbriefed : Snapshot.Card -> Snapshot.Card
unbriefed card =
    { card | briefing = "", briefingDoc = [] }


onBriefing : String -> Page.Model -> Expectation
onBriefing words =
    viewing
        >> Expect.all
            [ Query.findAll [ dataPart "briefing", dataPlace "focused" ] >> Query.count (Expect.equal 1)
            , Query.find [ dataPart "briefing", dataPlace "focused" ] >> Query.has [ exactText words ]
            , Query.findAll [ dataPiece "card", dataPlace "focused" ] >> Query.count (Expect.equal 0)
            ]


onThread : String -> Page.Model -> Expectation
onThread question =
    viewing
        >> Expect.all
            [ Query.findAll [ dataPart "briefing", dataPlace "focused" ] >> Query.count (Expect.equal 0)
            , Query.findAll [ dataPiece "card", dataPlace "focused" ] >> Query.count (Expect.equal 1)
            , Query.find [ dataPiece "card", dataPlace "focused" ] >> Query.has [ exactText question ]
            ]


{-| The page after the key, a capital letter with Shift held; as it was when the
page does nothing with the key.
-}
press : String -> Page.Model -> Page.Model
press key model =
    case keyed key model of
        Ok msg ->
            apply [ msg ] model

        Err _ ->
            model


keyed : String -> Page.Model -> Result Decode.Error Page.Msg
keyed key model =
    Decode.decodeValue (PageKeys.cardKeyDecoder model)
        (Encode.object
            [ ( "key", Encode.string key )
            , ( "ctrlKey", Encode.bool False )
            , ( "altKey", Encode.bool False )
            , ( "metaKey", Encode.bool False )
            , ( "shiftKey", Encode.bool (String.toUpper key == key) )
            , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
            ]
        )


board : Page.Model
board =
    shows 1 checkout search


shows : Int -> List Snapshot.Card -> List Snapshot.Card -> Page.Model
shows seq first second =
    TestPage.fresh |> apply [ TestPage.boardLoaded (snapshotOf seq first second) ]


changed : Int -> List Snapshot.Card -> List Snapshot.Card -> Page.Model -> Page.Model
changed seq first second =
    apply [ TestPage.boardLoaded (snapshotOf seq first second) ]


snapshotOf : Int -> List Snapshot.Card -> List Snapshot.Card -> Snapshot.Snapshot
snapshotOf seq first second =
    boardOfSessions seq [ { emptySession | session = "checkout", name = Just "checkout", cards = first }, searching second ]


searching : List Snapshot.Card -> Snapshot.Session
searching cards =
    { emptySession | session = "search", name = Just "search", cards = cards }


boardOfSessions : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOfSessions seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }


checkout : List Snapshot.Card
checkout =
    [ provider, form, mail ]


search : List Snapshot.Card
search =
    [ index ]


provider : Snapshot.Card
provider =
    let
        card : Snapshot.Card
        card =
            briefed "card-payments" "Cards are next." "c1" "Which provider?"
    in
    { card | details = [ { emptyDetail | option = Just "yes" } ] }


form : Snapshot.Card
form =
    briefed "card-payments" "Cards are next." "c2" "Keep the form?"


mail : Snapshot.Card
mail =
    briefed "receipts" "Receipts are next." "c3" "Which mail service?"


index : Snapshot.Card
index =
    briefed "search" "Search is next." "c4" "Which index?"


language : Snapshot.Card
language =
    briefed "search" "Search is next." "c6" "Which language?"


briefed : String -> String -> String -> String -> Snapshot.Card
briefed source briefing id question =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card
        | id = id
        , question = question
        , source = source
        , briefing = briefing
        , briefingDoc = RichText.fromText briefing
        , options = [ "yes", "no" ]
    }
