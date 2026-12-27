module WaitingMessageTest exposing (suite)

{-| A waiting session's long message on the page: folded to its first line,
opened by the owner, and folded again at the session's next wait.
-}

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag)


suite : Test
suite =
    describe "a waiting session's long message"
        [ scenarios
        , opening
        , whileWaiting
        , nextWait
        , saved
        ]


scenarios : Test
scenarios =
    describe "scenarios"
        [ test "it starts folded: what the session waits for and the first line, the steps behind the fold" <|
            \_ ->
                after [ loaded [ waiting "s1" ] ]
                    |> flagOf "s1"
                    |> Expect.all
                        [ Query.find [ tag "summary" ] >> Query.find [ part "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                        , Query.find [ tag "summary" ] >> Query.find [ part "first-line" ] >> Query.has [ exactText "I'll run the migration now." ]
                        , Query.find [ part "rest" ] >> Query.findAll [ tag "li" ] >> Query.count (Expect.equal 2)
                        , isClosed
                        ]
        , test "pressing the first line sends that the session's message is open" <|
            \_ ->
                after [ loaded [ waiting "s1" ] ]
                    |> flagOf "s1"
                    |> Query.find [ tag "details" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                    |> Event.expect (Main.WaitingToggled "s1" True)
        , test "opening it asks nothing" <|
            \_ ->
                Main.requestsFor (modelAfter [ loaded [ waiting "s1" ] ]) (Main.WaitingToggled "s1" True)
                    |> Expect.equal []
        , test "a session also listed as waiting on Work shows its status there and keeps its flag and message on Threads" <|
            \_ ->
                let
                    listed : Board.Running
                    listed =
                        Fixtures.running "s1"

                    board : Board.Board
                    board =
                        boardAt 1 [ waiting "s1" ]

                    bothLists : Main.Msg
                    bothLists =
                        Main.BoardLoaded Nothing (Ok { board | running = [ { listed | status = "waiting", waitingFor = "permission prompt" } ] })
                in
                ( Main.update bothLists onWork |> Tuple.first |> viewing, after [ bothLists ] )
                    |> Expect.all
                        [ Tuple.first
                            >> Query.find [ dataPiece "work-session" ]
                            >> Query.find [ part "status" ]
                            >> Query.has [ exactText "waiting: permission prompt" ]
                        , Tuple.second
                            >> flagOf "s1"
                            >> Expect.all
                                [ Query.find [ part "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                                , Query.find [ part "first-line" ] >> Query.has [ exactText "I'll run the migration now." ]
                                ]
                        ]
        ]


opening : Test
opening =
    describe "as the owner opens and closes it"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        after row.messages
                            |> flagOf row.session
                            |> row.expectation
            )
            [ { name = "once opened the message is drawn open"
              , messages = [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True ]
              , session = "s1"
              , expectation = isOpen
              }
            , { name = "the owner closes it again"
              , messages = [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True, Main.WaitingToggled "s1" False ]
              , session = "s1"
              , expectation = isClosed
              }
            , { name = "opening one session's message leaves another's folded"
              , messages = [ loaded [ waiting "s1", waiting "s2" ], Main.WaitingToggled "s1" True ]
              , session = "s2"
              , expectation = isClosed
              }
            ]
        )


whileWaiting : Test
whileWaiting =
    describe "it stays open while the session still waits"
        (List.map
            (\( name, poll ) ->
                test name <|
                    \_ ->
                        after [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True, poll ]
                            |> flagOf "s1"
                            |> isOpen
            )
            [ ( "a poll that changes the session and leaves it waiting", changed [ waiting "s1" ] )
            , ( "a poll that changes only another session", changed [ carriedOn "s2" ] )
            , ( "a poll where it waits for something else", changed [ waitingFor "input needed" "s1" ] )
            , ( "a whole board that shows it still waiting", loadedAt 2 [ waiting "s1", carriedOn "s2" ] )
            ]
        )


nextWait : Test
nextWait =
    describe "it is folded again at the next wait"
        (List.map
            (\( name, poll ) ->
                test name <|
                    \_ ->
                        after [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True, poll, changed [ waiting "s1" ] ]
                            |> flagOf "s1"
                            |> isClosed
            )
            [ ( "after a poll that shows the session carried on", changed [ carriedOn "s1" ] )
            , ( "after a whole board that shows it carried on", loadedAt 2 [ carriedOn "s1" ] )
            , ( "after a whole board without the session", loadedAt 2 [ carriedOn "s2" ] )
            ]
        )


saved : Test
saved =
    describe "in a report"
        [ test "encodeModel writes the open sessions as a list of names, each once" <|
            \_ ->
                modelAfter [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True, Main.WaitingToggled "s1" True ]
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.field "openWaiting" (Decode.list Decode.string))
                    |> Expect.equal (Ok [ "s1" ])
        , test "modelDecoder reads back the open message encodeModel wrote" <|
            \_ ->
                modelAfter [ loaded [ waiting "s1" ], Main.WaitingToggled "s1" True ]
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (viewing >> flagOf "s1" >> isOpen)
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        , test "with none open the field is left out, as in an older report, and that model reads folded" <|
            \_ ->
                let
                    written : Encode.Value
                    written =
                        Main.encodeModel (modelAfter [ loaded [ waiting "s1" ] ])
                in
                ( Decode.decodeValue (Decode.field "openWaiting" Decode.value) written |> Result.toMaybe
                , Decode.decodeValue Main.modelDecoder written
                )
                    |> Expect.all
                        [ Tuple.first >> Expect.equal Nothing
                        , Tuple.second
                            >> Result.map (viewing >> flagOf "s1" >> isClosed)
                            >> Result.withDefault (Expect.fail "a model without openWaiting did not decode")
                        ]
        ]



-- helpers


{-| The page as fresh, open on the Work tab.
-}
onWork : Main.Model
onWork =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "work", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


modelAfter : List Main.Msg -> Main.Model
modelAfter msgs =
    List.foldl (\msg model -> Main.update msg model |> Tuple.first) Fixtures.fresh msgs


after : List Main.Msg -> Query.Single Main.Msg
after msgs =
    viewing (modelAfter msgs)


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


boardAt : Int -> List Board.Session -> Board.Board
boardAt seq sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }


loaded : List Board.Session -> Main.Msg
loaded =
    loadedAt 1


loadedAt : Int -> List Board.Session -> Main.Msg
loadedAt seq sessions =
    Main.BoardLoaded Nothing (Ok (boardAt seq sessions))


changed : List Board.Session -> Main.Msg
changed sessions =
    Main.BoardChanged Nothing (boardAt 2 sessions)


carriedOn : String -> Board.Session
carriedOn name =
    let
        base : Board.Session
        base =
            Fixtures.session [ cardOf ("c-" ++ name) ]
    in
    { base | session = name }


waiting : String -> Board.Session
waiting =
    waitingFor "permission prompt"


waitingFor : String -> String -> Board.Session
waitingFor what name =
    let
        base : Board.Session
        base =
            carriedOn name
    in
    { base
        | waiting =
            Just
                { waitingFor = what
                , message = "I'll run the migration now.\n\n1. Back up.\n2. Migrate."
                , messageDoc =
                    [ RichText.Paragraph [ RichText.Text "I'll run the migration now." ]
                    , RichText.ListBlock
                        { ordered = True
                        , start = 1
                        , items =
                            [ { task = Nothing, blocks = [ RichText.Paragraph [ RichText.Text "Back up." ] ] }
                            , { task = Nothing, blocks = [ RichText.Paragraph [ RichText.Text "Migrate." ] ] }
                            ]
                        }
                    ]
                }
    }


cardOf : String -> Board.Card
cardOf id =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = id }


flagOf : String -> Query.Single Main.Msg -> Query.Single Main.Msg
flagOf name view =
    view
        |> Query.find
            [ attribute (Html.Attributes.attribute "data-piece" "stack")
            , containing [ exactText name ]
            ]
        |> Query.find [ part "waiting" ]


isOpen : Query.Single msg -> Expect.Expectation
isOpen flag =
    flag
        |> Query.findAll [ tag "details", openAttribute ]
        |> Query.count (Expect.equal 1)


isClosed : Query.Single msg -> Expect.Expectation
isClosed flag =
    flag
        |> Expect.all
            [ Query.has [ tag "details" ]
            , Query.hasNot [ openAttribute ]
            ]


openAttribute : Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
