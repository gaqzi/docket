module Threads.SendMovesOnTest exposing (suite)

{-| What a send of a stack does to the active card: the one with data-place
"focused" or "typing", under a stack header labelled "active".
-}

import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Page.Page as Page
import Page.PageKeys as PageKeys
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, id)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPlace)
import Threads.Threads as Threads


suite : Test
suite =
    describe "the active card after a send"
        [ describe "a send of the stack the owner is on, with Shift+S or a click, makes the next open card active"
            (List.concatMap ownStackRow
                [ { name = "a finished stack moves on to the next stack's first card", cards = ( [ answered "c1", answered "c2" ], [ open "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c3", "s2" ) }
                , { name = "an answered card of the next stack is passed over", cards = ( [ answered "c1", answered "c2" ], [ answered "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c4", "s2" ) }
                , { name = "a parked card of the sent stack does not stay active", cards = ( [ answered "c1", parked "c2" ], [ open "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c3", "s2" ) }
                , { name = "a parked card of the next stack is passed over", cards = ( [ answered "c1", answered "c2" ], [ parked "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c4", "s2" ) }
                , { name = "an open card later in the sent stack comes before the next stack", cards = ( [ answered "c1", open "c2" ], [ open "c3", open "c4" ] ), before = "c1", sent = "s1", want = Just ( "c2", "s1" ) }
                , { name = "an open card earlier in the sent stack comes before the next stack", cards = ( [ open "c1", answered "c2" ], [ open "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c1", "s1" ) }
                , { name = "an open card the owner is on stays active", cards = ( [ answered "c1", open "c2" ], [ open "c3", open "c4" ] ), before = "c2", sent = "s1", want = Just ( "c2", "s1" ) }
                , { name = "with no open card from the sent stack on, the first open card of the page is next", cards = ( [ open "c1", open "c2" ], [ answered "c3", answered "c4" ] ), before = "c4", sent = "s2", want = Just ( "c1", "s1" ) }
                , { name = "the sent stack's open card comes before one skipped in an earlier stack", cards = ( [ open "c1", answered "c2" ], [ answered "c3", open "c4" ] ), before = "c3", sent = "s2", want = Just ( "c4", "s2" ) }
                , { name = "with only parked cards left nothing is active", cards = ( [ answered "c1", answered "c2" ], [ answered "c3", parked "c4" ] ), before = "c2", sent = "s1", want = Nothing }
                ]
            )
        , test "a send moves on to the next open card of the page, never to an opened earlier card" <|
            \_ ->
                twoStacks ( [ followUp "c2" ], [ open "c3" ] )
                    |> apply
                        [ Page.ThreadsMsg (Threads.EarlierPressed "c2" "c0")
                        , Page.ThreadsMsg (Threads.EarlierLoaded "c2" (Ok (open "c0")))
                        , Page.ThreadsMsg (Threads.CardFocused "c2")
                        , Page.ThreadsMsg (Threads.SendKeyed "s1")
                        ]
                    |> activeIs (Just ( "c3", "s2" ))
        , test "the next stack comes before a card skipped in an earlier stack" <|
            \_ ->
                loaded 1 [ stack "s1" [ open "c1" ], stack "s2" [ answered "c3" ], stack "s3" [ open "c5" ] ]
                    |> apply [ Page.ThreadsMsg (Threads.CardFocused "c3"), Page.ThreadsMsg (Threads.SendKeyed "s2") ]
                    |> activeIs (Just ( "c5", "s3" ))
        , describe "a click on Send in a stack the owner is not on"
            (List.map clickRow
                [ { name = "leaves an open card active", third = open "c3", before = [ Page.ThreadsMsg (Threads.CardFocused "c4") ], want = Just ( "c4", "s2" ) }
                , { name = "leaves an answered card active", third = answered "c3", before = [ Page.ThreadsMsg (Threads.CardFocused "c3") ], want = Just ( "c3", "s2" ) }
                , { name = "with nothing active makes the next open card active", third = open "c3", before = [], want = Just ( "c3", "s2" ) }
                ]
            )
        , describe "a send that sends nothing leaves the active card"
            (List.concatMap nothingSentRow
                [ { name = "with nothing answered in the stack", cards = [ parked "c1", open "c2" ], before = [ Page.ThreadsMsg (Threads.CardFocused "c1") ], want = Just ( "c1", "s1" ) }
                , { name = "while the stack's send is pending", cards = [ answered "c1", open "c2" ], before = [ Page.ThreadsMsg (Threads.SendPressed "s1"), Page.ThreadsMsg (Threads.CardFocused "c1") ], want = Just ( "c1", "s1" ) }
                ]
            )
        , test "an answer still in the queue counts, so its card is passed over" <|
            \_ ->
                twoStacks ( [ answered "c1", answered "c2" ], [ open "c3", open "c4" ] )
                    |> apply [ Page.ThreadsMsg (Threads.AnswerPressed "c3" "yes"), Page.ThreadsMsg (Threads.CardFocused "c2"), Page.ThreadsMsg (Threads.SendKeyed "s1") ]
                    |> activeIs (Just ( "c4", "s2" ))
        , test "a send docket refuses leaves the card it made active" <|
            \_ ->
                finishedFirst
                    |> apply [ Page.ThreadsMsg (Threads.SendKeyed "s1"), TestPage.replyRefused "page-1:1" "nothing to send" ]
                    |> activeIs (Just ( "c3", "s2" ))
        , test "the keys act on the card a send made active" <|
            \_ ->
                finishedFirst
                    |> apply [ Page.ThreadsMsg (Threads.SendKeyed "s1") ]
                    |> pressA
                    |> Expect.equal (Ok (Page.ThreadsMsg (Threads.OptionKeyed "c3" "yes")))
        , test "a send leaves a half-typed answer alone" <|
            \_ ->
                finishedFirst
                    |> apply [ Page.ThreadsMsg (Threads.FieldFocused "c3"), Page.ThreadsMsg (Threads.TypedChanged "c3" "the old host"), Page.ThreadsMsg (Threads.SendPressed "s1") ]
                    |> Expect.all
                        [ typingIs "c3" "s2"
                        , viewing >> Query.find [ id "card-c3" ] >> Query.has [ attribute (Html.Attributes.value "the old host") ]
                        ]
        , describe "a card that arrives while nothing is active"
            [ test "is tagged Start here and is not active" <|
                \_ ->
                    arrivedAfterBothSent
                        |> Expect.all
                            [ viewing >> Query.find [ id "card-c5" ] >> Query.has startHereTag
                            , activeIs Nothing
                            ]
            , test "is not answered by a key" <|
                \_ ->
                    arrivedAfterBothSent
                        |> pressA
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            ]
        , test "a card that arrives leaves the card being typed in alone" <|
            \_ ->
                twoStacks ( [ open "c1", open "c2" ], [ open "c3", open "c4" ] )
                    |> apply
                        [ Page.ThreadsMsg (Threads.FieldFocused "c3")
                        , Page.ThreadsMsg (Threads.TypedChanged "c3" "the old host")
                        , boardChanged 2 [ stack "s1" [ open "c1", open "c2", open "c5" ], stack "s2" [ open "c3", open "c4" ] ]
                        ]
                    |> Expect.all
                        [ typingIs "c3" "s2"
                        , viewing >> Query.findAll startHereTag >> Query.count (Expect.equal 0)
                        ]
        ]



-- ROWS


type alias OwnStackRow =
    { name : String
    , cards : ( List Snapshot.Card, List Snapshot.Card )
    , before : String
    , sent : String
    , want : Maybe ( String, String )
    }


ownStackRow : OwnStackRow -> List Test
ownStackRow row =
    List.map
        (\( how, send ) ->
            test (row.name ++ ", " ++ how) <|
                \_ ->
                    twoStacks row.cards
                        |> apply [ Page.ThreadsMsg (Threads.CardFocused row.before), send row.sent ]
                        |> activeIs row.want
        )
        sends


type alias ClickRow =
    { name : String
    , third : Snapshot.Card
    , before : List Page.Msg
    , want : Maybe ( String, String )
    }


clickRow : ClickRow -> Test
clickRow row =
    test row.name <|
        \_ ->
            twoStacks ( [ answered "c1", answered "c2" ], [ row.third, open "c4" ] )
                |> apply (row.before ++ [ Page.ThreadsMsg (Threads.SendPressed "s1") ])
                |> activeIs row.want


type alias NothingSentRow =
    { name : String
    , cards : List Snapshot.Card
    , before : List Page.Msg
    , want : Maybe ( String, String )
    }


nothingSentRow : NothingSentRow -> List Test
nothingSentRow row =
    List.map
        (\( how, send ) ->
            test (row.name ++ ", " ++ how) <|
                \_ ->
                    loaded 1 [ stack "s1" row.cards ]
                        |> apply (row.before ++ [ send "s1" ])
                        |> activeIs row.want
        )
        sends


sends : List ( String, String -> Page.Msg )
sends =
    [ ( "with Shift+S", Threads.SendKeyed >> Page.ThreadsMsg ), ( "with a click", Threads.SendPressed >> Page.ThreadsMsg ) ]



-- ASSERTIONS


{-| The active card and the session of its stack; Nothing for no active card.
-}
activeIs : Maybe ( String, String ) -> Page.Model -> Expectation
activeIs want =
    case want of
        Just ( card, session ) ->
            activeAs "focused" Nothing card session

        Nothing ->
            Expect.all
                [ focusAndTyping >> Expect.equal (Ok ( Nothing, Nothing ))
                , viewing >> Query.findAll [ dataPlace "focused" ] >> Query.count (Expect.equal 0)
                , viewing >> Query.findAll [ dataPlace "typing" ] >> Query.count (Expect.equal 0)
                , viewing >> Query.findAll [ activeLabel ] >> Query.count (Expect.equal 0)
                ]


typingIs : String -> String -> Page.Model -> Expectation
typingIs card session =
    activeAs "typing" (Just card) card session


activeAs : String -> Maybe String -> String -> String -> Page.Model -> Expectation
activeAs how typing card session =
    Expect.all
        [ focusAndTyping >> Expect.equal (Ok ( Just card, typing ))
        , viewing >> Query.find [ id ("card-" ++ card) ] >> Query.has [ dataPlace how ]
        , viewing >> Query.find [ id ("stack-" ++ session) ] >> Query.has [ activeLabel ]
        , viewing >> Query.findAll [ activeLabel ] >> Query.count (Expect.equal 1)
        ]


focusAndTyping : Page.Model -> Result Decode.Error ( Maybe String, Maybe String )
focusAndTyping model =
    Page.encodeModel model
        |> Decode.decodeValue
            (Decode.map2 Tuple.pair
                (Decode.field "focused" (Decode.nullable Decode.string))
                (Decode.field "typing" (Decode.nullable Decode.string))
            )


activeLabel : Selector
activeLabel =
    attribute (Html.Attributes.attribute "data-part" "active-label")


startHereTag : List Selector
startHereTag =
    [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "Start here" ]


pressA : Page.Model -> Result Decode.Error Page.Msg
pressA model =
    Decode.decodeValue (PageKeys.cardKeyDecoder model)
        (Encode.object
            [ ( "key", Encode.string "a" )
            , ( "ctrlKey", Encode.bool False )
            , ( "altKey", Encode.bool False )
            , ( "metaKey", Encode.bool False )
            , ( "shiftKey", Encode.bool False )
            , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
            ]
        )



-- PAGES


{-| s1 answered, s2 open, with the owner on c2.
-}
finishedFirst : Page.Model
finishedFirst =
    twoStacks ( [ answered "c1", answered "c2" ], [ open "c3", open "c4" ] )
        |> apply [ Page.ThreadsMsg (Threads.CardFocused "c2") ]


{-| Both stacks sent by click from c2, then c5 posted by s2.
-}
arrivedAfterBothSent : Page.Model
arrivedAfterBothSent =
    twoStacks ( [ answered "c1", answered "c2" ], [ answered "c3", answered "c4" ] )
        |> apply
            [ Page.ThreadsMsg (Threads.CardFocused "c2")
            , Page.ThreadsMsg (Threads.SendPressed "s1")
            , Page.ThreadsMsg (Threads.SendPressed "s2")
            , boardChanged 2
                [ stack "s1" [ answered "c1", answered "c2" ]
                , stack "s2" [ answered "c3", answered "c4", open "c5" ]
                ]
            ]


twoStacks : ( List Snapshot.Card, List Snapshot.Card ) -> Page.Model
twoStacks ( first, second ) =
    loaded 1 [ stack "s1" first, stack "s2" second ]


loaded : Int -> List Snapshot.Session -> Page.Model
loaded seq sessions =
    apply [ TestPage.boardLoaded (boardOf seq sessions) ] TestPage.fresh


boardChanged : Int -> List Snapshot.Session -> Page.Msg
boardChanged seq sessions =
    TestPage.boardChanged (boardOf seq sessions)


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board
    in
    { base | seq = seq, sessions = sessions }


stack : String -> List Snapshot.Card -> Snapshot.Session
stack name cards =
    let
        base : Snapshot.Session
        base =
            Fixtures.session cards
    in
    { base | session = name }


{-| An open card with no briefing, so that a send goes to the card itself.
-}
open : String -> Snapshot.Card
open cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, options = [ "yes", "no" ], briefing = "", briefingDoc = [] }


answered : String -> Snapshot.Card
answered cardId =
    let
        base : Snapshot.Card
        base =
            open cardId
    in
    { base | status = Answered, answer = "yes" }


{-| An answered card that continues the settled ask c0.
-}
followUp : String -> Snapshot.Card
followUp cardId =
    let
        base : Snapshot.Card
        base =
            answered cardId
    in
    { base | follows = Just { card = "c0", question = "Which host?", answer = "yes" } }


parked : String -> Snapshot.Card
parked cardId =
    let
        base : Snapshot.Card
        base =
            open cardId
    in
    { base | status = Later }
