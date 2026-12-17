module Main exposing (Model, Msg(..), init, main, requestsFor, update, view)

import Api
import Board exposing (Board, Card, Session, Status(..))
import Browser
import Dict exposing (Dict)
import Html exposing (Html, button, details, div, h2, h3, input, li, section, summary, text, ul)
import Html.Attributes exposing (class, disabled, id, value)
import Html.Events exposing (onClick, onInput, preventDefaultOn)
import Http
import Json.Decode as Decode


type alias Model =
    { page : String
    , board : Board
    , typed : Dict String String
    }


type Msg
    = Started
    | BoardLoaded (Result Http.Error Board)
    | AnswerPressed String String
    | LaterPressed String
    | TypedChanged String String
    | TypedUsed String
    | SendPressed String
    | ActionDone (Result Http.Error ())


main : Program { page : String } Model Msg
main =
    Browser.element
        { init = init
        , update = update
        , view = view
        , subscriptions = always Sub.none
        }


init : { page : String } -> ( Model, Cmd Msg )
init flags =
    let
        model =
            { page = flags.page, board = { seq = 0, sessions = [] }, typed = Dict.empty }
    in
    ( model, commandsFor model Started )


update : Msg -> Model -> ( Model, Cmd Msg )
update msg model =
    case msg of
        BoardLoaded (Ok board) ->
            ( { model | board = board }, Cmd.none )

        TypedChanged card text ->
            ( { model | typed = Dict.insert card text model.typed }, Cmd.none )

        TypedUsed card ->
            ( { model | typed = Dict.remove card model.typed }, commandsFor model msg )

        _ ->
            ( model, commandsFor model msg )


{-| The requests a message sets off; update turns exactly these into commands.
-}
requestsFor : Model -> Msg -> List Api.Request
requestsFor model msg =
    case msg of
        Started ->
            [ Api.boardRequest model.page ]

        AnswerPressed card answer ->
            [ Api.answerRequest model.page card answer ]

        LaterPressed card ->
            [ Api.laterRequest model.page card ]

        TypedChanged _ _ ->
            []

        TypedUsed card ->
            case Maybe.map String.trim (Dict.get card model.typed) of
                Just answer ->
                    if answer == "" then
                        []

                    else
                        [ Api.answerRequest model.page card (Maybe.withDefault answer (Dict.get card model.typed)) ]

                Nothing ->
                    []

        SendPressed session ->
            [ Api.sendRequest model.page session ]

        ActionDone (Ok ()) ->
            [ Api.boardRequest model.page ]

        ActionDone (Err _) ->
            []

        BoardLoaded _ ->
            []


commandsFor : Model -> Msg -> Cmd Msg
commandsFor model msg =
    requestsFor model msg
        |> List.map (send msg)
        |> Cmd.batch


send : Msg -> Api.Request -> Cmd Msg
send msg request =
    let
        expect =
            case msg of
                ActionDone _ ->
                    Http.expectJson BoardLoaded Board.decoder

                Started ->
                    Http.expectJson BoardLoaded Board.decoder

                _ ->
                    Http.expectWhatever ActionDone
    in
    Http.request
        { method = request.method
        , headers = List.map (\( k, v ) -> Http.header k v) request.headers
        , url = request.url
        , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
        , expect = expect
        , timeout = Nothing
        , tracker = Nothing
        }


view : Model -> Html Msg
view model =
    div [] (List.map (viewSession model.typed) model.board.sessions)


viewSession : Dict String String -> Session -> Html Msg
viewSession typed session =
    let
        shown =
            List.filter (\c -> c.status /= Sent) session.cards

        answered =
            List.length (List.filter (\c -> c.status == Answered) session.cards)
    in
    div []
        (h2 [] [ text session.project ]
            :: List.map (viewSource typed) (bySource shown)
            ++ [ button
                    [ id ("send-" ++ session.session)
                    , disabled (answered == 0)
                    , onClick (SendPressed session.session)
                    ]
                    [ text (sendLabel answered) ]
               ]
        )


sendLabel : Int -> String
sendLabel n =
    if n == 1 then
        "Send 1 answer"

    else
        "Send " ++ String.fromInt n ++ " answers"


{-| Cards grouped by source, sources in order of first appearance.
-}
bySource : List Card -> List ( Card, List Card )
bySource cards =
    List.foldl
        (\c groups ->
            if List.any (\( first, _ ) -> first.source == c.source) groups then
                List.map
                    (\( first, members ) ->
                        if first.source == c.source then
                            ( first, members ++ [ c ] )

                        else
                            ( first, members )
                    )
                    groups

            else
                groups ++ [ ( c, [ c ] ) ]
        )
        []
        cards


viewSource : Dict String String -> ( Card, List Card ) -> Html Msg
viewSource typed ( first, cards ) =
    section []
        [ h3 [] [ text first.source ]
        , div [] [ text ("Blocks: " ++ first.blocks) ]
        , ul [] (List.map (viewCard typed) cards)
        ]


viewCard : Dict String String -> Card -> Html Msg
viewCard typed card =
    li [ id ("card-" ++ card.id) ]
        ([ div [] [ text card.question ]
         , div [] [ text card.recommendation ]
         , div [] [ text card.why ]
         ]
            ++ viewStatus card
            ++ List.indexedMap (viewOption card) card.options
            ++ [ button [ onClick (LaterPressed card.id) ] [ text "later" ]
               , input
                    [ value (Maybe.withDefault "" (Dict.get card.id typed))
                    , onInput (TypedChanged card.id)
                    , onEnter (TypedUsed card.id)
                    ]
                    []
               , button [ onClick (TypedUsed card.id) ] [ text "Use" ]
               ]
            ++ List.map viewDetail card.details
        )


onEnter : Msg -> Html.Attribute Msg
onEnter msg =
    preventDefaultOn "keydown"
        (Decode.field "key" Decode.string
            |> Decode.andThen
                (\key ->
                    if key == "Enter" then
                        Decode.succeed ( msg, True )

                    else
                        Decode.fail "not Enter"
                )
        )


viewDetail : Board.Detail -> Html Msg
viewDetail detail =
    details []
        [ summary [] [ text detail.title ]
        , div [] [ text detail.body ]
        ]


viewStatus : Card -> List (Html Msg)
viewStatus card =
    case card.status of
        Answered ->
            [ div [ class "status" ] [ text ("answered: " ++ card.answer) ] ]

        Later ->
            [ div [ class "status" ] [ text "later" ] ]

        _ ->
            []


viewOption : Card -> Int -> String -> Html Msg
viewOption card index option =
    let
        label =
            if index == 0 then
                option ++ " (suggested)"

            else
                option
    in
    button [ onClick (AnswerPressed card.id option) ] [ text label ]
