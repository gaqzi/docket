module Page.BeadTitles exposing
    ( BeadHover
    , BeadTitle(..)
    , Context
    , Msg(..)
    , State
    , askNext
    , beadTitle
    , decoder
    , encode
    , endHover
    , initial
    , reportStep
    , restored
    , update
    , viewBeadTitle
    )

{-| The titles of beads, on the sources of the stacks and for the link under the
pointer: their state, what their messages do to it, how it is saved and how the
title box is drawn. It asks for nothing itself: a request is returned as an
effect.
-}

import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Dict exposing (Dict)
import Html exposing (Attribute, Html, div, text)
import Html.Attributes exposing (attribute, class, style)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Linkify as Linkify
import Kit.ReportStep as ReportStep
import Kit.RichView exposing (Anchor)
import Kit.SavedFields exposing (encodeMaybe)
import Set exposing (Set)
import State.Snapshot.Bead exposing (Bead)


{-| The hovered link, the titles read, the ids whose requests are on their way,
the ids already asked for, and the one whose title the next request waits for.
-}
type alias State =
    { beadHover : Maybe BeadHover
    , beadTitles : Dict String String
    , beadsInFlight : Set String
    , beadsTried : Set String
    , titleAwaited : Maybe String
    }


initial : State
initial =
    { beadHover = Nothing
    , beadTitles = Dict.empty
    , beadsInFlight = Set.empty
    , beadsTried = Set.empty
    , titleAwaited = Nothing
    }


{-| The bead link the pointer is on: its id, where it sits, and why no title came.
-}
type alias BeadHover =
    { id : String
    , anchor : Anchor
    , error : Maybe String
    }


type Msg
    = BeadHovered String String Anchor
    | BeadHoverEnded
    | BeadTitled String (Result String Bead)


{-| What the titles read and do not own: the id of the page, the prefixes of the
snapshot's bead ids, and each topic and source the page draws with its project, in page
order.
-}
type alias Context =
    { page : String
    , prefixes : List String
    , sources : List ( String, String )
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        BeadHovered id project anchor ->
            let
                asking : Bool
                asking =
                    not (Dict.member id state.beadTitles || Set.member id state.beadsInFlight)
            in
            ( { state
                | beadHover = Just { id = id, anchor = anchor, error = Nothing }
                , beadsInFlight =
                    if asking then
                        Set.insert id state.beadsInFlight

                    else
                        state.beadsInFlight
                , beadsTried =
                    if asking then
                        Set.insert id state.beadsTried

                    else
                        state.beadsTried
              }
            , if asking then
                [ ask context.page id project ]

              else
                []
            )

        BeadHoverEnded ->
            ( endHover state, [] )

        BeadTitled id result ->
            askNext context (keepBeadTitle id result (endTitleRequest id state))


{-| Asks for the next source's title, when there is one to ask for, and notes the
request.
-}
askNext : Context -> State -> ( State, List (Effect Msg) )
askNext context state =
    case titleToAsk context state of
        Just ( id, project ) ->
            ( { state
                | titleAwaited = Just id
                , beadsInFlight = Set.insert id state.beadsInFlight
                , beadsTried = Set.insert id state.beadsTried
              }
            , [ ask context.page id project ]
            )

        Nothing ->
            ( state, [] )


ask : String -> String -> String -> Effect Msg
ask page id project =
    Ask (Requests.beadRequest page id project) (Requests.beadResult >> BeadTitled id)


{-| The bead id and project of the first source in page order whose title the
page has not asked for; none while a source's title is on its way.

Titles are asked one at a time because the server refuses more than four bead
requests at once. A title that failed is not asked for again when the snapshot
changes.

-}
titleToAsk : Context -> State -> Maybe ( String, String )
titleToAsk context state =
    if state.titleAwaited /= Nothing then
        Nothing

    else
        context.sources
            |> List.filter (\( source, _ ) -> isBeadId context.prefixes source && isUntried state source)
            |> List.head


isBeadId : List String -> String -> Bool
isBeadId prefixes source =
    Linkify.split "" prefixes source == [ Linkify.BeadId source ]


isUntried : State -> String -> Bool
isUntried state id =
    not (Set.member id state.beadsTried || Dict.member id state.beadTitles)


{-| Notes that the bead's title request has had its reply.
-}
endTitleRequest : String -> State -> State
endTitleRequest id state =
    { state
        | beadsInFlight = Set.remove id state.beadsInFlight
        , titleAwaited =
            if state.titleAwaited == Just id then
                Nothing

            else
                state.titleAwaited
    }


{-| Keeps the title of a bead read, or notes why the pointed-at link has none.
-}
keepBeadTitle : String -> Result String Bead -> State -> State
keepBeadTitle id result state =
    case result of
        Ok bead ->
            if bead.id == id then
                { state | beadTitles = Dict.insert id bead.title state.beadTitles }

            else
                state

        Err error ->
            { state | beadHover = Maybe.map (failHover id error) state.beadHover }


failHover : String -> String -> BeadHover -> BeadHover
failHover id error hover =
    if hover.id == id then
        { hover | error = Just error }

    else
        hover


{-| Takes the pointer off the link.
-}
endHover : State -> State
endHover state =
    { state | beadHover = Nothing }


{-| A restored page's titles, with the live page's bead requests made and in
flight, which are not saved.
-}
restored : State -> State -> State
restored live saved =
    { saved | beadsInFlight = live.beadsInFlight, beadsTried = live.beadsTried, titleAwaited = live.titleAwaited }


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        BeadHovered _ _ _ ->
            ReportStep.Listed "BeadHovered"

        BeadHoverEnded ->
            ReportStep.Listed "BeadHoverEnded"

        BeadTitled _ _ ->
            ReportStep.Listed "BeadTitled"


encode : State -> List ( String, Encode.Value )
encode state =
    encodeBeadTitles state.beadTitles ++ encodeBeadHover state.beadHover


{-| The titles of beads asked for; nothing when none is, as a page saved before them.
-}
encodeBeadTitles : Dict String String -> List ( String, Encode.Value )
encodeBeadTitles titles =
    if Dict.isEmpty titles then
        []

    else
        [ ( "beadTitles", Encode.dict identity Encode.string titles ) ]


{-| The hovered bead link; nothing when none is, as a page saved before it.
-}
encodeBeadHover : Maybe BeadHover -> List ( String, Encode.Value )
encodeBeadHover maybeHover =
    case maybeHover of
        Nothing ->
            []

        Just hover ->
            [ ( "beadHover"
              , Encode.object
                    [ ( "id", Encode.string hover.id )
                    , ( "anchor", Encode.object [ ( "left", Encode.float hover.anchor.left ), ( "bottom", Encode.float hover.anchor.bottom ) ] )
                    , ( "error", encodeMaybe hover.error )
                    ]
              )
            ]


{-| Reads back what encode wrote, with no bead requests in flight; a page saved
before bead titles reads none.
-}
decoder : Decoder State
decoder =
    Decode.map2 (\titles hover -> { initial | beadTitles = titles, beadHover = hover })
        (Decode.oneOf [ Decode.field "beadTitles" (Decode.dict Decode.string), Decode.succeed Dict.empty ])
        (Decode.oneOf [ Decode.field "beadHover" (Decode.nullable beadHoverDecoder), Decode.succeed Nothing ])


beadHoverDecoder : Decoder BeadHover
beadHoverDecoder =
    Decode.map3 BeadHover
        (Decode.field "id" Decode.string)
        (Decode.field "anchor" (Decode.map2 Anchor (Decode.field "left" Decode.float) (Decode.field "bottom" Decode.float)))
        (Decode.field "error" (Decode.nullable Decode.string))


viewBeadTitle : State -> Html msg
viewBeadTitle state =
    case state.beadHover of
        Just hover ->
            case ( hover.error, Dict.get hover.id state.beadTitles ) of
                ( Just error, _ ) ->
                    beadTitle { anchor = Just hover.anchor, content = TitleFailed error }

                ( Nothing, Just title ) ->
                    beadTitle { anchor = Just hover.anchor, content = TitleShown title }

                ( Nothing, Nothing ) ->
                    text ""

        Nothing ->
            text ""


{-| What the title box holds: the title read, or why there is none.
-}
type BeadTitle
    = TitleShown String
    | TitleFailed String


{-| The box that shows a bead's title while the pointer is on its link. With an
anchor it is placed under the link; with none it is drawn where it is put.
-}
beadTitle : { anchor : Maybe Anchor, content : BeadTitle } -> Html msg
beadTitle config =
    let
        ( state, words ) =
            case config.content of
                TitleShown title ->
                    ( "title", title )

                TitleFailed error ->
                    ( "error", error )

        box : List (Attribute a) -> Html a
        box extra =
            div
                ([ class "bead-title-box"
                 , attribute "data-piece" "bead-title"
                 , attribute "data-state" state
                 ]
                    ++ extra
                )
                [ text words ]
    in
    case config.anchor of
        Nothing ->
            box []

        Just anchor ->
            div
                [ class "bead-title-place"
                , style "position" "absolute"
                , style "top" (String.fromFloat anchor.bottom ++ "px")
                , style "left" "0"
                , style "right" "0"
                , style "display" "flex"
                , style "pointer-events" "none"
                ]
                [ div
                    [ style "flex-basis" (String.fromFloat anchor.left ++ "px")
                    , style "flex-shrink" "1"
                    , style "flex-grow" "0"
                    ]
                    []
                , box [ style "flex-shrink" "0" ]
                ]
