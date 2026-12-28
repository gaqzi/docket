module Page.Modals exposing
    ( BeadContent(..)
    , BeadModal
    , Context
    , FileModal
    , Msg(..)
    , State
    , beadPanel
    , closeBead
    , closeFile
    , decoder
    , encode
    , fileLineScroll
    , fileLines
    , filePanel
    , initial
    , outsideClicksHeard
    , reportStep
    , update
    , viewBeadPanel
    , viewFilePanel
    )

{-| The panel of a bead and the panel of a file, which stand over the page in
the same place, one at a time: what they hold, what their messages do to that,
how they are saved and how they are drawn.
-}

import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Html exposing (Html, button, div, img, span, text)
import Html.Attributes exposing (attribute, class, id, src, style)
import Html.Events exposing (onClick)
import Html.Lazy
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.ReportStep as ReportStep
import Kit.RichText as RichText
import Kit.RichView exposing (beadTag, viewPieces)
import Kit.Scroll exposing (scrollIntoViewIn)
import State.Snapshot.Bead as Bead exposing (Bead)
import State.Snapshot.FileContent as FileContent exposing (FileContent(..))


type alias State =
    { bead : Maybe BeadModal
    , file : Maybe FileModal
    }


initial : State
initial =
    { bead = Nothing
    , file = Nothing
    }


type Msg
    = BeadOpened String String
    | BeadLoaded String (Result String Bead)
    | BeadClosed
    | FileOpened String String (Maybe Int)
    | FileLoaded String String (Result String FileContent)
    | FileClosed


{-| What the panels read and do not own.
-}
type alias Context =
    { page : String }


{-| The open bead panel: the id asked for and what is known of it.
-}
type alias BeadModal =
    { id : String
    , content : BeadContent
    }


{-| What the bead panel holds: nothing yet, the bead, or why there is none.
-}
type BeadContent
    = BeadLoading
    | BeadShown Bead
    | BeadFailed String


{-| The open file panel: the session and path asked for and what is known of it.
-}
type alias FileModal =
    { session : String
    , path : String
    , content : FileContent
    , line : Maybe Int
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        BeadOpened id project ->
            ( { state | bead = Just { id = id, content = BeadLoading }, file = Nothing }
            , [ Ask (Requests.beadRequest context.page id project) (Requests.beadResult >> BeadLoaded id) ]
            )

        BeadLoaded id result ->
            ( { state | bead = Maybe.map (withBeadResult id result) state.bead }, [] )

        BeadClosed ->
            ( closeBead state, [] )

        FileOpened session path line ->
            ( { state | file = Just { session = session, path = path, content = FileLoading, line = line }, bead = Nothing }
            , [ Ask (Requests.fileRequest context.page session path) (Requests.fileResult >> FileLoaded session path) ]
            )

        FileLoaded session path result ->
            ( { state | file = Maybe.map (withFileResult session path result) state.file }
            , scrollToFileLine session path result state.file
            )

        FileClosed ->
            ( closeFile state, [] )


closeBead : State -> State
closeBead state =
    { state | bead = Nothing }


closeFile : State -> State
closeFile state =
    { state | file = Nothing }


{-| How a report lists the message.
-}
reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        BeadOpened _ _ ->
            ReportStep.Listed "BeadOpened"

        BeadLoaded _ _ ->
            ReportStep.Listed "BeadLoaded"

        BeadClosed ->
            ReportStep.Listed "BeadClosed"

        FileOpened _ _ _ ->
            ReportStep.Listed "FileOpened"

        FileLoaded _ _ _ ->
            ReportStep.Listed "FileLoaded"

        FileClosed ->
            ReportStep.Listed "FileClosed"


{-| Whether a click outside the bead has anything to close: a bead panel is open,
whatever it shows, and not behind the dialog of a lost thread.
-}
outsideClicksHeard : Bool -> State -> Bool
outsideClicksHeard lostThreadOpen state =
    state.bead /= Nothing && not lostThreadOpen


{-| What the panel holds once a bead or an error arrives; a bead that is not
the one the panel waits for, and an error of another id, are left out.
-}
withBeadResult : String -> Result String Bead -> BeadModal -> BeadModal
withBeadResult id result panel =
    if id /= panel.id then
        panel

    else
        case result of
            Ok bead ->
                if bead.id == panel.id then
                    { panel | content = BeadShown bead }

                else
                    panel

            Err error ->
                { panel | content = BeadFailed error }


{-| What the panel holds once a file or an error arrives; an answer for another
session or path than the one the panel waits for is left out.
-}
withFileResult : String -> String -> Result String FileContent -> FileModal -> FileModal
withFileResult session path result panel =
    if session /= panel.session || path /= panel.path then
        panel

    else
        case result of
            Ok content ->
                { panel | content = content }

            Err error ->
                { panel | content = FileContent.FileFailed error }


{-| Brings the asked line of an arrived file into view in the panel; nothing for
an error, an answer for another file, or a file asked with no line.
-}
scrollToFileLine : String -> String -> Result String FileContent -> Maybe FileModal -> List (Effect Msg)
scrollToFileLine session path result panel =
    case fileLineScroll session path result panel of
        Just ( containerId, id ) ->
            [ Do (scrollIntoViewIn containerId id) ]

        Nothing ->
            []


{-| The panel and line element to scroll to for an arrived file, or Nothing for
an error, an image, an answer for another session or path, a file asked with no
line, or a line the file does not have.
-}
fileLineScroll : String -> String -> Result String FileContent -> Maybe FileModal -> Maybe ( String, String )
fileLineScroll session path result panel =
    case ( Result.toMaybe result |> Maybe.andThen textOfFile, panel ) of
        ( Just body, Just open ) ->
            case open.line of
                Just n ->
                    if session == open.session && path == open.path && n >= 1 && n <= List.length (fileLines body) then
                        Just ( "file-panel", "file-line-" ++ String.fromInt n )

                    else
                        Nothing

                Nothing ->
                    Nothing

        _ ->
            Nothing


textOfFile : FileContent -> Maybe String
textOfFile content =
    case content of
        FileContent.FileShown body ->
            Just body

        FileContent.FileColoured body _ ->
            Just body

        _ ->
            Nothing


{-| The panels' fields of the page's saved state, each null when closed.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    [ ( "bead", Maybe.map encodeBeadPanel state.bead |> Maybe.withDefault Encode.null )
    , ( "file", Maybe.map encodeFilePanel state.file |> Maybe.withDefault Encode.null )
    ]


{-| Reads what encode wrote from the page's saved state; a field left out, as in
a page saved before it, is closed.
-}
decoder : Decoder State
decoder =
    Decode.map2 State
        (Decode.oneOf [ Decode.field "bead" (Decode.nullable beadPanelDecoder), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "file" (Decode.nullable filePanelDecoder), Decode.succeed Nothing ])


encodeBeadPanel : BeadModal -> Encode.Value
encodeBeadPanel panel =
    Encode.object
        (( "id", Encode.string panel.id )
            :: (case panel.content of
                    BeadLoading ->
                        [ ( "state", Encode.string "loading" ) ]

                    BeadShown bead ->
                        [ ( "state", Encode.string "shown" ), ( "bead", Bead.encode bead ) ]

                    BeadFailed error ->
                        [ ( "state", Encode.string "error" ), ( "error", Encode.string error ) ]
               )
        )


beadPanelDecoder : Decoder BeadModal
beadPanelDecoder =
    Decode.map2 BeadModal
        (Decode.field "id" Decode.string)
        (Decode.field "state" Decode.string
            |> Decode.andThen
                (\state ->
                    case state of
                        "loading" ->
                            Decode.succeed BeadLoading

                        "shown" ->
                            Decode.map BeadShown (Decode.field "bead" Bead.decoder)

                        "error" ->
                            Decode.map BeadFailed (Decode.field "error" Decode.string)

                        _ ->
                            Decode.fail ("unknown bead panel state " ++ state)
                )
        )


encodeFilePanel : FileModal -> Encode.Value
encodeFilePanel panel =
    Encode.object
        (( "session", Encode.string panel.session )
            :: ( "path", Encode.string panel.path )
            :: ( "line", Maybe.map Encode.int panel.line |> Maybe.withDefault Encode.null )
            :: FileContent.encodeFileContent panel.content
        )


filePanelDecoder : Decoder FileModal
filePanelDecoder =
    Decode.map4 FileModal
        (Decode.field "session" Decode.string)
        (Decode.field "path" Decode.string)
        FileContent.fileContentDecoder
        (Decode.oneOf [ Decode.field "line" (Decode.nullable Decode.int), Decode.succeed Nothing ])


viewBeadPanel : (Msg -> msg) -> Maybe BeadModal -> Html msg
viewBeadPanel toMsg panel =
    case panel of
        Just open ->
            beadPanel { id = open.id, content = open.content, onClose = toMsg BeadClosed }

        Nothing ->
            text ""


{-| The panel over the board that shows a bead, its id first, a close button
always, and the bead's parts when it has them.
-}
beadPanel : { id : String, content : BeadContent, onClose : msg } -> Html msg
beadPanel config =
    div
        [ class "bead-panel"
        , attribute "data-piece" "bead-panel"
        , attribute "data-state" (beadState config.content)
        ]
        (div [ class "bead-head" ]
            [ span [ attribute "data-part" "id", class "bead-id" ] [ text config.id ]
            , button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            ]
            :: viewBeadContent config.content
        )


beadState : BeadContent -> String
beadState content =
    case content of
        BeadLoading ->
            "loading"

        BeadShown _ ->
            "shown"

        BeadFailed _ ->
            "error"


viewBeadContent : BeadContent -> List (Html msg)
viewBeadContent content =
    case content of
        BeadLoading ->
            []

        BeadShown bead ->
            div [ attribute "data-part" "title", class "bead-title" ] [ text bead.title ]
                :: viewBeadLabels bead.labels
                ++ div [ attribute "data-part" "status", class "bead-status" ] [ text bead.status ]
                :: List.filterMap identity
                    [ viewBeadField "description" "Description" bead.description
                    , viewBeadField "design" "Design" bead.design
                    , viewBeadField "acceptance-criteria" "Acceptance criteria" bead.acceptanceCriteria
                    , viewBeadField "notes" "Notes" bead.notes
                    ]

        BeadFailed error ->
            [ div [ attribute "data-part" "error", class "bead-error" ] [ text error ] ]


{-| The line of a bead's labels, a tag each; nothing when there are none.
-}
viewBeadLabels : List String -> List (Html msg)
viewBeadLabels labels =
    if List.isEmpty labels then
        []

    else
        [ div [ attribute "data-part" "labels", class "bead-tags" ]
            (List.map beadTag labels)
        ]


viewBeadField : String -> String -> Maybe String -> Maybe (Html msg)
viewBeadField part label value_ =
    Maybe.map
        (\body ->
            div [ class "bead-field" ]
                [ div [ class "bead-label" ] [ text label ]
                , div [ attribute "data-part" part, style "white-space" "pre-wrap" ] [ text body ]
                ]
        )
        value_


viewFilePanel : (Msg -> msg) -> Maybe FileModal -> Html msg
viewFilePanel toMsg panel =
    case panel of
        Just open ->
            filePanel { path = open.path, content = open.content, line = open.line, onClose = toMsg FileClosed }

        Nothing ->
            text ""


{-| The panel over the board that shows a file, its path first, a close button
always, and the file's text in one block that keeps its line breaks.
-}
filePanel : { path : String, content : FileContent, line : Maybe Int, onClose : msg } -> Html msg
filePanel config =
    div
        [ class "file-panel"
        , id "file-panel"
        , attribute "data-piece" "file-panel"
        , attribute "data-state" (fileState config.content)
        ]
        (div [ class "file-head" ]
            [ span [ attribute "data-part" "path", class "file-path" ] [ text config.path ]
            , button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            ]
            :: viewFileContent config.line config.content
        )


fileState : FileContent -> String
fileState content =
    case content of
        FileLoading ->
            "loading"

        FileShown _ ->
            "shown"

        FileColoured _ _ ->
            "shown"

        FileImage _ _ ->
            "shown"

        FileFailed _ ->
            "error"


viewFileContent : Maybe Int -> FileContent -> List (Html msg)
viewFileContent line content =
    case content of
        FileLoading ->
            []

        FileShown body ->
            [ lazyViewFileText line body ]

        FileColoured _ tokens ->
            [ lazyViewColouredText line tokens ]

        FileImage mime data ->
            [ img [ attribute "data-part" "image", class "file-image", src ("data:" ++ mime ++ ";base64," ++ data) ] [] ]

        FileFailed error ->
            [ div [ attribute "data-part" "error", class "file-error" ] [ text error ] ]


{-| Lazy, because a big file is one element per line and the page renders on
every poll and keystroke while the panel is open; the file and its marked line
change only when the panel does.
-}
lazyViewFileText : Maybe Int -> String -> Html msg
lazyViewFileText =
    Html.Lazy.lazy2 (\line body -> viewFileText line body)


viewFileText : Maybe Int -> String -> Html msg
viewFileText line body =
    div [ attribute "data-part" "text", class "file-text", style "white-space" "pre-wrap" ]
        (List.indexedMap (\index lineText -> viewFileLine line index [ text lineText ]) (fileLines body))


{-| Lazy as lazyViewFileText is; the tokens are split into lines only when drawn.
-}
lazyViewColouredText : Maybe Int -> List RichText.Token -> Html msg
lazyViewColouredText =
    Html.Lazy.lazy2 (\line tokens -> viewColouredText line tokens)


viewColouredText : Maybe Int -> List RichText.Token -> Html msg
viewColouredText line tokens =
    div [ attribute "data-part" "text", class "file-text file-text-coloured", style "white-space" "pre-wrap" ]
        (List.indexedMap (\index lineTokens -> viewFileLine line index (viewPieces lineTokens)) (tokenLines tokens))


viewFileLine : Maybe Int -> Int -> List (Html msg) -> Html msg
viewFileLine marked index content =
    let
        number : Int
        number =
            index + 1
    in
    span
        ([ attribute "data-part" "line"
         , attribute "data-line" (String.fromInt number)
         , id ("file-line-" ++ String.fromInt number)
         ]
            ++ (if marked == Just number then
                    [ attribute "data-marked" "true", class "file-line-marked" ]

                else
                    []
               )
        )
        content


{-| A file's text as its lines, each keeping the break that ended it; a final
break ends the last line without starting another.
-}
fileLines : String -> List String
fileLines body =
    case List.reverse (String.split "\n" body) of
        "" :: brokenLines ->
            List.reverse (List.map (\l -> l ++ "\n") brokenLines)

        last :: brokenLines ->
            List.reverse (last :: List.map (\l -> l ++ "\n") brokenLines)

        [] ->
            []


{-| Tokens as lines, cut where fileLines cuts their text: a token that runs over
several lines is cut into one of its class on each.
-}
tokenLines : List RichText.Token -> List (List RichText.Token)
tokenLines tokens =
    let
        ( unbroken, linesReversed ) =
            List.foldl
                (\token lines -> List.foldl (addToLines token.class) lines (fileLines token.text))
                ( [], [] )
                tokens
    in
    if List.isEmpty unbroken then
        List.reverse linesReversed

    else
        List.reverse (List.reverse unbroken :: linesReversed)


{-| Adds a part of a token to the line being built, whose tokens are last first,
and ends that line if the part ends in a break.
-}
addToLines : String -> String -> ( List RichText.Token, List (List RichText.Token) ) -> ( List RichText.Token, List (List RichText.Token) )
addToLines tokenClass part ( current, linesReversed ) =
    let
        longer : List RichText.Token
        longer =
            { class = tokenClass, text = part } :: current
    in
    if String.endsWith "\n" part then
        ( [], List.reverse longer :: linesReversed )

    else
        ( longer, linesReversed )
