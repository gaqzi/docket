module State.Snapshot.FileContent exposing (FileContent(..), encodeFileContent, fileContentDecoder)

{-| What the file modal holds, and how a saved page writes and reads it.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.RichText as RichText


{-| What the file modal holds: nothing yet, the file's text, the text with the tokens that colour it, an image as its type and base64 data, or why there is none.
-}
type FileContent
    = FileLoading
    | FileShown String
    | FileColoured String (List RichText.Token)
    | FileImage String String
    | FileFailed String


encodeFileContent : FileContent -> List ( String, Encode.Value )
encodeFileContent content =
    case content of
        FileLoading ->
            [ ( "state", Encode.string "loading" ) ]

        FileShown text ->
            encodeShownText text

        -- A report holds the text alone, so a coloured file is no larger in it than a plain one.
        FileColoured text _ ->
            encodeShownText text

        FileImage mime data ->
            [ ( "state", Encode.string "image" ), ( "type", Encode.string mime ), ( "data", Encode.string data ) ]

        FileFailed error ->
            [ ( "state", Encode.string "error" ), ( "error", Encode.string error ) ]


encodeShownText : String -> List ( String, Encode.Value )
encodeShownText text =
    [ ( "state", Encode.string "shown" ), ( "text", Encode.string text ) ]


fileContentDecoder : Decoder FileContent
fileContentDecoder =
    Decode.field "state" Decode.string
        |> Decode.andThen
            (\state ->
                case state of
                    "loading" ->
                        Decode.succeed FileLoading

                    "shown" ->
                        Decode.map FileShown (Decode.field "text" Decode.string)

                    "image" ->
                        Decode.map2 FileImage (Decode.field "type" Decode.string) (Decode.field "data" Decode.string)

                    "error" ->
                        Decode.map FileFailed (Decode.field "error" Decode.string)

                    _ ->
                        Decode.fail ("unknown file panel state " ++ state)
            )
