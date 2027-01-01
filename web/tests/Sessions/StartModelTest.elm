module Sessions.StartModelTest exposing (suite)

{-| The model a start is on, on the form "Start a session" opens and on the one
"Start work on selected" opens.
-}

import Expect exposing (Expectation)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.StartFixtures exposing (failed, form, landed, listed, refused, reload, restoredFrom, start, storageAfter, storageAtLoad, tickAlpha, ticked, valued)
import Sessions.StartForm as StartForm
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, disabled, exactText, id, tag)
import TestPage exposing (apply, flags, viewing)


suite : Test
suite =
    describe "the model of a start"
        [ onTheForm "Start a session" "start-button" [] start
        , onTheForm "Start work on selected" "start-selected" [ tickAlpha "al-2" ] ticked
        , stored
        ]


{-| The form that a press of the button with this id opens on the page. Once a
start is taken, again makes the button work anew.
-}
onTheForm : String -> String -> List Page.Msg -> Page.Model -> Test
onTheForm name button again page =
    let
        opened : Page.Model
        opened =
            page |> pressed button |> apply [ listed ]

        filledIn : Page.Model
        filledIn =
            apply
                [ Page.StartFormMsg (StartForm.StartProjectPicked "docket")
                , Page.StartFormMsg (StartForm.StartModePicked "auto")
                , Page.StartFormMsg (StartForm.StartPromptTyped "fix it")
                ]
                opened

        sentOnOpus : Page.Model
        sentOnOpus =
            filledIn |> picked "opus" |> pressed "start-submit"

        closed : Page.Model -> Page.Model
        closed =
            pressed "start-close"

        reopened : Page.Model -> Page.Model
        reopened =
            pressed button >> apply [ listed ]
    in
    describe ("on the form of " ++ name)
        [ test "is picked under the mode from a dropdown labelled Model of Fable, Opus and Sonnet, with Sonnet chosen" <|
            \_ ->
                opened
                    |> form
                    |> Query.children []
                    |> Query.index 2
                    |> Expect.all
                        [ Query.has [ tag "label", containing [ exactText "Model" ] ]
                        , Query.find [ tag "select" ]
                            >> Query.findAll [ tag "option" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 3)
                                , Query.index 0 >> Query.has [ valued "fable", exactText "Fable", selected False ]
                                , Query.index 1 >> Query.has [ valued "opus", exactText "Opus", selected False ]
                                , Query.index 2 >> Query.has [ valued "sonnet", exactText "Sonnet", selected True ]
                                ]
                        ]
        , test "sends sonnet when none is picked" <|
            \_ ->
                sends "sonnet" filledIn
        , test "sends the model picked" <|
            \_ ->
                sends "opus" (picked "opus" filledIn)
        , test "keeps the pick over a close and a new open" <|
            \_ ->
                filledIn
                    |> picked "fable"
                    |> closed
                    |> reopened
                    |> chosen "fable"
        , test "is Sonnet again once docket has taken a start" <|
            \_ ->
                apply (landed :: again) sentOnOpus
                    |> reopened
                    |> chosen "sonnet"
        , test "stays that of a refused start, and is sent again" <|
            \_ ->
                apply [ refused ] sentOnOpus
                    |> Expect.all [ chosen "opus", sends "opus" ]
        , test "shows that of a waiting start and cannot be changed" <|
            \_ ->
                apply [ failed, Page.StartFormMsg (StartForm.StartModelPicked "fable") ] sentOnOpus
                    |> Expect.all
                        [ chosen "opus"
                        , form >> Query.find [ id "start-model" ] >> Query.has [ disabled True ]
                        ]
        , test "is shown as a report saved it" <|
            \_ ->
                filledIn
                    |> picked "fable"
                    |> restoredFrom
                    |> chosen "fable"
        ]


stored : Test
stored =
    let
        entry : List ( String, Encode.Value ) -> Encode.Value
        entry model =
            Encode.object
                [ ( "id", Encode.string "page-1:s1" )
                , ( "start"
                  , Encode.object
                        (( "project", Encode.string "docket" )
                            :: ( "mode", Encode.string "auto" )
                            :: ( "prompt", Encode.string "fix it" )
                            :: model
                        )
                  )
                ]

        refusedEntry : List ( String, Encode.Value ) -> Encode.Value
        refusedEntry model =
            Decode.decodeValue (Decode.keyValuePairs Decode.value) (entry model)
                |> Result.map (\fields -> Encode.object (( "refused", Encode.string "no" ) :: fields))
                |> Result.withDefault Encode.null

        onOpus : List ( String, Encode.Value )
        onOpus =
            [ ( "model", Encode.string "opus" ) ]
    in
    describe "a stored start"
        [ test "waits with its model after a reload" <|
            \_ ->
                reload "page-2" [ entry onOpus ]
                    |> Expect.all [ pressed "start-button" >> chosen "opus" ]
        , test "is stored with the model it was submitted on" <|
            \_ ->
                storageAfter [ Page.StartFormMsg (StartForm.StartModelPicked "opus"), Page.StartFormMsg StartForm.StartSubmitted ] (apply [ Page.StartFormMsg StartForm.StartOpened, listed ] start) []
                    |> List.map (Decode.decodeValue (Decode.at [ "start", "model" ] Decode.string))
                    |> Expect.equal [ Ok "opus" ]
        , test "that waits without a model is on Sonnet and is kept as it was" <|
            \_ ->
                Expect.all
                    [ \held -> reload "page-2" held |> pressed "start-button" |> chosen "sonnet"
                    , storageAtLoad "page-2" >> Expect.equal [ entry [] ]
                    ]
                    [ entry [] ]
        , test "that was refused without a model is on Sonnet" <|
            \_ ->
                reload "page-2" [ refusedEntry [] ]
                    |> chosen "sonnet"
        , test "that a report saved without a model is on Sonnet" <|
            \_ ->
                opening savedWithoutModel
                    |> pressed "start-button"
                    |> Expect.all
                        [ form >> Query.has [ valued "fix it" ]
                        , chosen "sonnet"
                        ]
        , test "that was refused on a model comes back on it" <|
            \_ ->
                reload "page-2" [ refusedEntry onOpus ]
                    |> chosen "opus"
        ]


{-| The page that opens the report holding this saved page.
-}
opening : String -> Page.Model
opening saved =
    Main.init { flags | page = "page-2", report = Just "r1" }
        |> Tuple.first
        |> apply
            [ ("{\"restoreFrom\":\"model\",\"messages\":[],\"scroll\":{\"x\":0,\"y\":0},\"model\":" ++ saved ++ "}")
                |> Decode.decodeString Page.reportDecoder
                |> Result.mapError Decode.errorToString
                |> Page.ReportLoaded
            ]


{-| A page main saved before a start had a model.
-}
savedWithoutModel : String
savedWithoutModel =
    """{"page":"page-1","board":{"seq":0,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false,"reportList":false,"start":{"shown":true,"project":"shop","mode":"plan","prompt":"fix it","unlisted":"tmux does not answer","made":0}}"""


{-| The page once the button with this id is pressed.
-}
pressed : String -> Page.Model -> Page.Model
pressed button page =
    page
        |> viewing
        |> Query.find [ id button ]
        |> Event.simulate Event.click
        |> take page


{-| The page once this is picked in the dropdown Model.
-}
picked : String -> Page.Model -> Page.Model
picked model page =
    page
        |> form
        |> Query.find [ id "start-model" ]
        |> Event.simulate (Event.input model)
        |> take page


{-| The page after the message of the event; as it was when there is none.
-}
take : Page.Model -> Event.Event Page.Msg -> Page.Model
take page event =
    case Event.toResult event of
        Ok msg ->
            apply [ msg ] page

        Err _ ->
            page


selected : Bool -> Test.Html.Selector.Selector
selected =
    Html.Attributes.selected >> attribute


chosen : String -> Page.Model -> Expectation
chosen model =
    form
        >> Query.find [ id "start-model" ]
        >> Query.findAll [ tag "option", selected True ]
        >> Expect.all
            [ Query.count (Expect.equal 1)
            , Query.index 0 >> Query.has [ valued model ]
            ]


{-| A press of Start posts one start with this model.
-}
sends : String -> Page.Model -> Expectation
sends model page =
    case page |> form |> Query.find [ id "start-submit" ] |> Event.simulate Event.click |> Event.toResult of
        Ok msg ->
            Main.requestsFor page msg
                |> List.filter (\request -> request.url == "/api/sessions/start")
                |> List.filterMap .body
                |> List.map (Decode.decodeValue (Decode.field "model" Decode.string))
                |> Expect.equal [ Ok model ]

        Err why ->
            Expect.fail why
