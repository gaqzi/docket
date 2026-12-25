module IdleAboutTest exposing (suite)

{-| What a stack says its session was about: the session's name as its heading
and, while it is flagged idle, the owner's last message and the session's last
response. The boards are read from the JSON docket serves.
-}

import Board
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText exposing (Block(..), Inline(..))
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import Time


suite : Test
suite =
    describe "what a stack says its session was about"
        [ saying
        , headed
        , shown
        , folded
        , opening
        , later
        , removing
        , replaced
        , saved
        ]


saying : Test
saying =
    describe "an idle session with a name and both messages"
        [ test "is headed by its name, without its id, and keeps its element id" <|
            \_ ->
                loaded [ ( idle, said ) ]
                    |> stack "s1"
                    |> Expect.all
                        [ Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText "Fix fonts" ]
                        , Query.hasNot [ Selector.text "s1" ]
                        ]
        , test "shows the flag, then the owner's message, then the response, before the ended mark" <|
            \_ ->
                loaded [ ( { idle | ended = True }, said ) ]
                    |> stack "s1"
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1
                            >> Query.children []
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ dataPart "idle", Selector.exactText "idle since 10:42" ]
                                , Query.index 1 >> Query.has [ dataPart "last-prompt" ]
                                , Query.index 2 >> Query.has [ dataPart "last-response" ]
                                ]
                        , Query.index 2 >> Query.has [ dataPart "session-mark" ]
                        ]
        , test "keeps what docket started it with between the heading and the flag" <|
            \_ ->
                loaded [ ( { idle | firstPrompt = Just "fix it" }, said ) ]
                    |> stack "s1"
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ dataPart "first-prompt", Selector.exactText "fix it" ]
                        , Query.index 2
                            >> Query.children []
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ dataPart "idle" ]
                                , Query.index 1 >> Query.has [ dataPart "last-prompt" ]
                                , Query.index 2 >> Query.has [ dataPart "last-response" ]
                                ]
                        ]
        , test "labels both, shows them whole and draws the response as rich text" <|
            \_ ->
                loaded [ ( idle, said ) ]
                    |> stack "s1"
                    |> Expect.all
                        [ Query.find [ dataPart "last-prompt" ]
                            >> Expect.all
                                [ Query.has [ Selector.text "You:" ]
                                , Query.has [ Selector.text "Make the headings smaller" ]
                                , Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 0)
                                ]
                        , Query.find [ dataPart "last-response" ]
                            >> Expect.all
                                [ Query.has [ Selector.text "Session:" ]
                                , Query.has [ Selector.text "Done: the headings are " ]
                                , Query.find [ Selector.tag "strong" ] >> Query.has [ Selector.text "20 px" ]
                                , Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 0)
                                ]
                        ]
        , test "shows the owner's message as plain text, markup and all" <|
            \_ ->
                loaded [ ( idle, { said | prompt = Just "**not bold**" } ) ]
                    |> stack "s1"
                    |> Query.find [ dataPart "last-prompt" ]
                    |> Expect.all
                        [ Query.has [ Selector.text "**not bold**" ]
                        , Query.findAll [ Selector.tag "strong" ] >> Query.count (Expect.equal 0)
                        ]
        ]


headed : Test
headed =
    describe "the heading of a busy session's stack"
        (List.map
            (\( label, name, heading ) ->
                test label <|
                    \_ ->
                        loaded [ ( withCard "c1", { nothingSaid | name = name } ) ]
                            |> stack "s1"
                            |> Query.find [ dataPart "session" ]
                            |> Query.has [ Selector.exactText heading ]
            )
            [ ( "is the session's name", Just "Plan the backlog", "Plan the backlog" )
            , ( "is the id when the board gives no name", Nothing, "s1" )
            ]
        )


shown : Test
shown =
    describe "which messages a stack shows"
        (List.map
            (\row ->
                test row.label <|
                    \_ ->
                        loaded [ ( row.session, row.about ) ]
                            |> stack "s1"
                            |> Expect.all
                                [ Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText "Fix fonts" ]
                                , Query.findAll [ dataPart "last-prompt" ] >> Query.count (Expect.equal row.prompts)
                                , Query.findAll [ dataPart "last-response" ] >> Query.count (Expect.equal row.responses)
                                ]
            )
            [ { label = "no You line with no message from the owner", session = idle, about = { said | prompt = Nothing }, prompts = 0, responses = 1 }
            , { label = "no Session line with no response", session = idle, about = { said | response = [] }, prompts = 1, responses = 0 }
            , { label = "the flag alone with neither", session = idle, about = { said | prompt = Nothing, response = [] }, prompts = 0, responses = 0 }
            , { label = "neither when the session is not flagged idle", session = withCard "c1", about = said, prompts = 0, responses = 0 }
            , { label = "neither in the flag of a waiting session", session = waiting, about = said, prompts = 0, responses = 0 }
            ]
        )


folded : Test
folded =
    describe "a long message"
        [ describe "is folded to its first line, the whole of it behind the fold"
            (List.map
                (\row ->
                    test row.label <|
                        \_ ->
                            loaded [ ( idle, row.about ) ]
                                |> stack "s1"
                                |> Query.find [ dataPart row.part ]
                                |> Expect.all
                                    [ isClosed
                                    , Query.find [ Selector.tag "summary" ]
                                        >> Query.find [ dataPart "first-line" ]
                                        >> Expect.all
                                            [ Query.has row.firstLine
                                            , Query.hasNot row.notInFirstLine
                                            ]
                                    , Query.find [ dataPart "rest" ] >> Query.has row.rest
                                    ]
                )
                [ { label = "the owner's one line of 201 characters is cut after 200"
                  , about = { said | prompt = Just (String.repeat 199 "a" ++ "bc") }
                  , part = "last-prompt"
                  , firstLine = [ Selector.text (String.repeat 199 "a" ++ "b"), Selector.text "…" ]
                  , notInFirstLine = [ Selector.text "bc" ]
                  , rest = [ Selector.text (String.repeat 199 "a" ++ "bc") ]
                  }
                , { label = "the owner's several lines show only the first"
                  , about = { said | prompt = Just "Two things:\nthe header\nthe footer" }
                  , part = "last-prompt"
                  , firstLine = [ Selector.exactText "Two things:" ]
                  , notInFirstLine = [ Selector.text "the header" ]
                  , rest = [ Selector.text "Two things:", Selector.text "the header", Selector.text "the footer" ]
                  }
                , { label = "the response's two paragraphs show only the first"
                  , about = { said | response = [ Paragraph [ Text "Two things:" ], Paragraph [ Text "The footer." ] ] }
                  , part = "last-response"
                  , firstLine = [ Selector.exactText "Two things:" ]
                  , notInFirstLine = [ Selector.text "The footer." ]
                  , rest = [ Selector.text "The footer." ]
                  }
                , { label = "the response is cut after 200 characters of visible text, across its styles"
                  , about = { said | response = [ Paragraph [ Text (String.repeat 150 "a"), Strong [ Text (String.repeat 50 "b" ++ "c") ] ] ] }
                  , part = "last-response"
                  , firstLine = [ Selector.text (String.repeat 150 "a"), Selector.text (String.repeat 50 "b"), Selector.text "…" ]
                  , notInFirstLine = [ Selector.text "bc" ]
                  , rest = [ Selector.text (String.repeat 50 "b" ++ "c") ]
                  }
                ]
            )
        , test "is not folded at exactly 200 characters on one line" <|
            \_ ->
                loaded [ ( idle, { said | prompt = Just (String.repeat 199 "a" ++ "b") } ) ]
                    |> stack "s1"
                    |> Query.find [ dataPart "last-prompt" ]
                    |> Expect.all
                        [ Query.has [ Selector.text (String.repeat 199 "a" ++ "b") ]
                        , Query.hasNot [ Selector.text "…" ]
                        , Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "that starts with no line of text shows only Session until pressed"
            (List.map
                (\( label, response, tag ) ->
                    test label <|
                        \_ ->
                            loaded [ ( idle, { said | response = response } ) ]
                                |> stack "s1"
                                |> Query.find [ dataPart "last-response" ]
                                |> Expect.all
                                    [ isClosed
                                    , Query.find [ Selector.tag "summary" ] >> Query.has [ Selector.text "Session" ]
                                    , Query.findAll [ dataPart "first-line" ] >> Query.count (Expect.equal 0)
                                    , Query.find [ dataPart "rest" ] >> Query.has [ Selector.tag tag ]
                                    ]
                )
                [ ( "a table", [ Table { align = [ RichText.AlignNone ], head = [ [ Text "Port" ] ], rows = [ [ [ Text "8080" ] ] ] } ], "table" )
                , ( "a rule", [ Rule, Paragraph [ Text "After the rule." ] ], "hr" )
                ]
            )
        ]


opening : Test
opening =
    describe "a folded message"
        [ describe "is open only once the owner opens it"
            (List.map
                (\row ->
                    test row.label <|
                        \_ ->
                            loaded [ ( idle, long ), ( { idle | session = "s2" }, { long | name = Just "Other" } ) ]
                                |> row.steps
                                |> stack row.session
                                |> Query.find [ dataPart row.part ]
                                |> row.expectation
                )
                [ { label = "the owner's message opens", steps = press True "s1" "last-prompt", session = "s1", part = "last-prompt", expectation = isOpen }
                , { label = "the response opens", steps = press True "s1" "last-response", session = "s1", part = "last-response", expectation = isOpen }
                , { label = "the owner closes it again", steps = press True "s1" "last-prompt" >> press False "s1" "last-prompt", session = "s1", part = "last-prompt", expectation = isClosed }
                , { label = "opening the owner's message leaves the response folded", steps = press True "s1" "last-prompt", session = "s1", part = "last-response", expectation = isClosed }
                , { label = "opening the response leaves the owner's message folded", steps = press True "s1" "last-response", session = "s1", part = "last-prompt", expectation = isClosed }
                , { label = "opening one session's message leaves another's folded", steps = press True "s1" "last-prompt", session = "s2", part = "last-prompt", expectation = isClosed }
                ]
            )
        , describe "stays open over a later poll"
            (List.map
                (\( label, poll ) ->
                    test label <|
                        \_ ->
                            loaded [ ( idle, long ) ]
                                |> press True "s1" "last-prompt"
                                |> press True "s1" "last-response"
                                |> apply [ poll ]
                                |> stack "s1"
                                |> Expect.all
                                    [ Query.find [ dataPart "last-prompt" ] >> isOpen
                                    , Query.find [ dataPart "last-response" ] >> isOpen
                                    ]
                )
                [ ( "a changes reply with the session still idle", changed [ ( idle, { long | name = Just "Renamed" } ) ] )
                , ( "a whole board that shows it still idle", Main.BoardLoaded Nothing (Ok (boardOf 2 [ ( idle, long ) ])) )
                ]
            )
        , describe "is folded again when the session's flag has gone and come back"
            (List.map
                (\( label, gone ) ->
                    test label <|
                        \_ ->
                            loaded [ ( idle, long ) ]
                                |> press True "s1" "last-prompt"
                                |> press True "s1" "last-response"
                                |> apply [ gone, Main.BoardChanged Nothing (boardOf 3 [ ( idle, long ) ]) ]
                                |> stack "s1"
                                |> Expect.all
                                    [ Query.find [ dataPart "last-prompt" ] >> isClosed
                                    , Query.find [ dataPart "last-response" ] >> isClosed
                                    ]
                )
                [ ( "by a changes reply", changed [ ( withCard "c1", { nothingSaid | name = Just "Fix fonts" } ) ] )
                , ( "by a whole board", Main.BoardLoaded Nothing (Ok (boardOf 2 [ ( withCard "c1", nothingSaid ) ])) )
                ]
            )
        , test "asks docket for nothing when opened, and the press is recorded as it was" <|
            \_ ->
                let
                    model : Main.Model
                    model =
                        loaded [ ( idle, long ) ]
                in
                case toggle True "s1" "last-prompt" model of
                    Ok msg ->
                        ( Main.requestsFor model msg, Decode.decodeValue Main.msgDecoder (Main.encodeMsg msg) )
                            |> Expect.equal ( [], Ok msg )

                    Err why ->
                        Expect.fail why
        ]


later : Test
later =
    describe "a changes reply"
        (List.map
            (\row ->
                test row.label <|
                    \_ ->
                        loaded [ ( idle, row.before ) ]
                            |> apply [ changed [ ( idle, row.after ) ] ]
                            |> stack "s1"
                            |> Expect.all
                                (List.concat
                                    [ [ Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText row.heading ] ]
                                    , lineReads "last-prompt" row.prompt
                                    , lineReads "last-response" row.response
                                    ]
                                )
            )
            [ { label = "with a new name replaces the heading", before = said, after = { said | name = Just "Fix footers" }, heading = "Fix footers", prompt = [ "Make the headings smaller" ], response = [ "20 px" ] }
            , { label = "with no name takes the heading back to the id", before = said, after = { said | name = Nothing }, heading = "s1", prompt = [ "Make the headings smaller" ], response = [ "20 px" ] }
            , { label = "with new messages replaces both", before = said, after = { said | prompt = Just "Now the footer", response = [ Paragraph [ Text "Footer done." ] ] }, heading = "Fix fonts", prompt = [ "Now the footer" ], response = [ "Footer done." ] }
            , { label = "with no messages takes both away", before = said, after = { said | prompt = Nothing, response = [] }, heading = "Fix fonts", prompt = [], response = [] }
            ]
        )


{-| The line is absent for no words, and else holds each of them.
-}
lineReads : String -> List String -> List (Query.Single Main.Msg -> Expectation)
lineReads part words =
    (Query.findAll [ dataPart part ] >> Query.count (Expect.equal (min 1 (List.length words))))
        :: List.map (\word -> Query.find [ dataPart part ] >> Query.has [ Selector.text word ]) words


removing : Test
removing =
    describe "removing the stack of a named session"
        [ test "asks by name and posts the remove by id" <|
            \_ ->
                let
                    asked : Main.Model
                    asked =
                        apply [ Main.RemovePressed "s1" ] (loaded [ ( idle, said ) ])
                in
                asked
                    |> stack "s1"
                    |> Expect.all
                        [ Query.find [ dataPart "remove-question" ] >> Query.has [ Selector.exactText "Remove Fix fonts from the docket?" ]
                        , \_ ->
                            case yes "s1" asked of
                                Ok msg ->
                                    Main.requestsFor asked msg
                                        |> List.map .url
                                        |> Expect.equal [ "/api/sessions/s1/remove" ]

                                Err why ->
                                    Expect.fail why
                        ]
        , describe "leaves a line saying Removed and the name"
            (List.map
                (\( label, after ) ->
                    test label <|
                        \_ ->
                            let
                                asked : Main.Model
                                asked =
                                    apply [ Main.RemovePressed "s1" ] (loaded [ ( idle, said ) ])
                            in
                            case yes "s1" asked of
                                Ok msg ->
                                    after msg asked
                                        |> view
                                        |> Query.find [ dataPart "removed" ]
                                        |> Query.has [ Selector.exactText "Removed Fix fonts" ]

                                Err why ->
                                    Expect.fail why
                )
                [ ( "while the remove is not yet taken", \msg -> apply [ msg ] )
                , ( "once the board no longer holds the session"
                  , \msg -> apply [ msg, Main.ChangeReplied "page-1:1" (Sync.Landed 2), changed [ ( removed, nothingSaid ) ] ]
                  )
                , ( "when docket refused the remove", \msg -> apply [ msg, refusal ] )
                , ( "after a reload, on a board without the session"
                  , \msg asked -> reloaded msg asked |> apply [ Main.BoardLoaded Nothing (Ok (boardOf 2 [])) ]
                  )
                , ( "in a restored report, of a remove not yet taken", \msg -> apply [ msg ] >> restored )
                , ( "in a restored report, of a refused remove", \msg -> apply [ msg, refusal ] >> restored )
                ]
            )
        ]


refusal : Main.Msg
refusal =
    Main.ChangeReplied "page-1:1" (Sync.Refused "unknown session s1")


{-| A page loaded anew, finding what the message left in storage.
-}
reloaded : Main.Msg -> Main.Model -> Main.Model
reloaded msg model =
    let
        held : List Encode.Value
        held =
            List.foldl Fixtures.storageWrite [] (Main.unsentWritesFor model msg)
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (Encode.encode 0 (Encode.list identity held)), touch = False, connection = Fixtures.connection }
        |> Tuple.first


{-| A page that restored the report filed from this one; the fresh page, which
has no line, when the saved page does not decode.
-}
restored : Main.Model -> Main.Model
restored filed =
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply
            [ Main.ReportLoaded
                (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Result.toMaybe (reread filed) })
            ]


replaced : Test
replaced =
    let
        other : Board.Session
        other =
            withCard "c2"
    in
    describe "the mark of a replaced session"
        [ describe "calls its successor what the successor's heading does"
            (List.map
                (\row ->
                    test row.label <|
                        \_ ->
                            loaded (( replacedByS2, nothingSaid ) :: row.successor)
                                |> row.first
                                |> view
                                |> Query.find [ Selector.id "stack-s1" ]
                                |> Query.find [ dataPart "session-mark" ]
                                |> Query.has row.reads
                )
                [ { label = "the name, for a successor with no stack", successor = [ ( bare "s2", { nothingSaid | name = Just "Plan" } ) ], first = identity, reads = [ Selector.exactText "replaced by Plan" ] }
                , { label = "the id, for a successor with no name", successor = [ ( bare "s2", nothingSaid ) ], first = identity, reads = [ Selector.exactText "replaced by s2" ] }
                , { label = "the id, for a successor the board does not hold", successor = [], first = identity, reads = [ Selector.exactText "replaced by s2" ] }
                , { label = "the id, for a successor the owner has removed"
                  , successor = [ ( { other | session = "s2" }, { nothingSaid | name = Just "Plan" } ) ]
                  , first = remove "s2"
                  , reads = [ Selector.exactText "replaced by s2" ]
                  }
                ]
            )
        , test "its button reads the successor's name and still follows by id" <|
            \_ ->
                loaded [ ( replacedByS2, nothingSaid ), ( { other | session = "s2" }, { nothingSaid | name = Just "Plan" } ) ]
                    |> stack "s1"
                    |> Query.find [ Selector.tag "button", dataPart "successor" ]
                    |> Expect.all
                        [ Query.has [ Selector.exactText "Plan" ]
                        , Event.simulate Event.click >> Event.expect (Main.SuccessorPressed "s2")
                        ]
        ]


saved : Test
saved =
    describe "in a report"
        [ test "the saved page reads back with the name and both messages, folded" <|
            \_ ->
                loaded [ ( idle, long ) ]
                    |> reread
                    |> Result.map
                        (stack "s1"
                            >> Expect.all
                                [ Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText "Fix fonts" ]
                                , Query.find [ dataPart "last-prompt" ] >> isClosed
                                , Query.find [ dataPart "last-response" ] >> isClosed
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        , test "the saved page reads back with its opened messages open" <|
            \_ ->
                loaded [ ( idle, long ) ]
                    |> press True "s1" "last-prompt"
                    |> press True "s1" "last-response"
                    |> reread
                    |> Result.map
                        (stack "s1"
                            >> Expect.all
                                [ Query.find [ dataPart "last-prompt" ] >> isOpen
                                , Query.find [ dataPart "last-response" ] >> isOpen
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the encoded model did not decode")
        ]


reread : Main.Model -> Result Decode.Error Main.Model
reread =
    Main.encodeModel >> Decode.decodeValue Main.modelDecoder



-- THE BOARD, AS DOCKET SERVES IT


type alias About =
    { name : Maybe String
    , prompt : Maybe String
    , response : RichText.Doc
    }


said : About
said =
    { name = Just "Fix fonts"
    , prompt = Just "Make the headings smaller"
    , response = [ Paragraph [ Text "Done: the headings are ", Strong [ Text "20 px" ], Text " now." ] ]
    }


{-| Both messages of more than one line.
-}
long : About
long =
    { said
        | prompt = Just "Two things:\nthe header\nthe footer"
        , response = [ Paragraph [ Text "Both done." ], Paragraph [ Text "The footer too." ] ]
    }


nothingSaid : About
nothingSaid =
    { name = Nothing, prompt = Nothing, response = [] }


bare : String -> Board.Session
bare id =
    let
        base : Board.Session
        base =
            Fixtures.session []
    in
    { base | session = id }


{-| s1, idle since 10:42 UTC on 25 December.
-}
idle : Board.Session
idle =
    let
        base : Board.Session
        base =
            bare "s1"
    in
    { base | idleSince = Just (at 10 42) }


withCard : String -> Board.Session
withCard cardId =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    Fixtures.session [ { card | id = cardId } ]


waiting : Board.Session
waiting =
    let
        base : Board.Session
        base =
            withCard "c1"
    in
    { base | waiting = Just { waitingFor = "permission prompt", message = "May I?", messageDoc = RichText.fromText "May I?" } }


removed : Board.Session
removed =
    let
        base : Board.Session
        base =
            bare "s1"
    in
    { base | removed = True }


replacedByS2 : Board.Session
replacedByS2 =
    let
        base : Board.Session
        base =
            withCard "c1"
    in
    { base | replacedBy = Just "s2" }


at : Int -> Int -> Time.Posix
at hour minute =
    Time.millisToPosix (1798156800000 + (hour * 60 + minute) * 60000)


boardOf : Int -> List ( Board.Session, About ) -> Board.Board
boardOf seq sessions =
    Encode.object
        [ ( "seq", Encode.int seq )
        , ( "sessions", Encode.list sessionJson sessions )
        ]
        |> Decode.decodeValue Board.decoder
        |> Result.withDefault { notifications = Nothing, undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = [] }


{-| The session as the board writes it, with what docket adds about it, each
left out when there is none.
-}
sessionJson : ( Board.Session, About ) -> Encode.Value
sessionJson ( session, about ) =
    let
        fields : List ( String, Encode.Value )
        fields =
            Board.encode { notifications = Nothing, undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session ] }
                |> Decode.decodeValue (Decode.field "sessions" (Decode.index 0 (Decode.keyValuePairs Decode.value)))
                |> Result.withDefault []

        response : Maybe Encode.Value
        response =
            if List.isEmpty about.response then
                Nothing

            else
                Just (RichText.encode about.response)
    in
    [ ( "name", Maybe.map Encode.string about.name )
    , ( "lastPrompt", Maybe.map Encode.string about.prompt )
    , ( "lastMessageDoc", response )
    ]
        |> List.filterMap (\( key, value ) -> Maybe.map (Tuple.pair key) value)
        |> List.append fields
        |> Encode.object



-- THE PAGE


{-| The page at UTC, its board of these sessions replied at 19:44 on 25
December.
-}
loaded : List ( Board.Session, About ) -> Main.Model
loaded sessions =
    apply [ Main.ClockRead 0, Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)), Main.ReplyTimed (at 19 44) ] Fixtures.fresh


changed : List ( Board.Session, About ) -> Main.Msg
changed sessions =
    Main.BoardChanged Nothing (boardOf 2 sessions)


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


stack : String -> Main.Model -> Query.Single Main.Msg
stack session =
    view >> Query.find [ Selector.id ("stack-" ++ session) ]


yes : String -> Main.Model -> Result String Main.Msg
yes session =
    stack session
        >> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Yes" ] ]
        >> Event.simulate Event.click
        >> Event.toResult


{-| The page after the owner removed the session, the remove not yet taken.
-}
remove : String -> Main.Model -> Main.Model
remove session model =
    let
        asked : Main.Model
        asked =
            apply [ Main.RemovePressed session ] model
    in
    yes session asked
        |> Result.map (\msg -> apply [ msg ] asked)
        |> Result.withDefault model


{-| What the drawn message sends when its fold is opened or closed.
-}
toggle : Bool -> String -> String -> Main.Model -> Result String Main.Msg
toggle open session part =
    stack session
        >> Query.find [ dataPart part ]
        >> Query.find [ Selector.tag "details" ]
        >> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool open ) ] ) ]))
        >> Event.toResult


{-| The page after that fold was opened or closed, unchanged when it sends
nothing.
-}
press : Bool -> String -> String -> Main.Model -> Main.Model
press open session part model =
    toggle open session part model
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


isOpen : Query.Single msg -> Expectation
isOpen =
    Query.findAll [ Selector.tag "details", openAttribute ] >> Query.count (Expect.equal 1)


isClosed : Query.Single msg -> Expectation
isClosed =
    Expect.all
        [ Query.findAll [ Selector.tag "details" ] >> Query.count (Expect.equal 1)
        , Query.findAll [ openAttribute ] >> Query.count (Expect.equal 0)
        ]


openAttribute : Selector
openAttribute =
    Selector.attribute (Html.Attributes.attribute "open" "")


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
