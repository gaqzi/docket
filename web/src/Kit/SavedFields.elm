module Kit.SavedFields exposing (andMap, encodeFoldedProjects, encodeMaybe, foldedProjectsDecoder)

{-| How the page's saved state holds what more than one of its components keeps.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)


{-| The folded projects of one section, under the field's name; nothing when
none is, as a page saved before folding.
-}
encodeFoldedProjects : String -> Set String -> List ( String, Encode.Value )
encodeFoldedProjects field folded =
    if Set.isEmpty folded then
        []

    else
        [ ( field, Encode.set Encode.string folded ) ]


{-| Reads what encodeFoldedProjects wrote; none when the field is left out.
-}
foldedProjectsDecoder : String -> Decoder (Set String)
foldedProjectsDecoder field =
    Decode.oneOf [ Decode.field field (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ]


encodeMaybe : Maybe String -> Encode.Value
encodeMaybe =
    Maybe.map Encode.string >> Maybe.withDefault Encode.null


{-| One more field for a decoder of a function that takes many.
-}
andMap : Decoder a -> Decoder (a -> b) -> Decoder b
andMap =
    Decode.map2 (|>)
