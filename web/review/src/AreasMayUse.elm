module AreasMayUse exposing (rule)

{-| Which area of the page may use which other one, as
.beads/workflow-project-areas.json lists them. Every module of web/src but Main
stands in the folder of a subject, which is an area with `may_use`. An area
without it, such as a side, is no answer to whose folder a module is in. A
subject without `within` is not checked inside. In one with `within`, a folder
may use another there only when `within` says so, and one it does not list may
use none. Without an areas file it can read, every module is refused and no
import is checked.
-}

import Dict exposing (Dict)
import Elm.Syntax.Import exposing (Import)
import Elm.Syntax.Module as Module exposing (Module)
import Elm.Syntax.Node as Node exposing (Node)
import Json.Decode as Decode exposing (Decoder)
import Review.FilePattern as FilePattern
import Review.Rule as Rule exposing (Error, Rule)


type alias Area =
    { dirs : List String
    , mayUse : List String
    , within : Dict String (List String)
    }


type alias Context =
    { from : List String
    , areas : Result String (Dict String Area)
    }


rule : Rule
rule =
    Rule.newModuleRuleSchema "AreasMayUse" { from = [], areas = Err noAreasFile }
        |> Rule.withExtraFilesModuleVisitor
            (\files context -> { context | areas = subjectsIn (Dict.values files) })
            [ FilePattern.include "../.beads/workflow-project-areas.json" ]
        |> Rule.withModuleDefinitionVisitor
            (\node context ->
                let
                    here : Context
                    here =
                        { context | from = Module.moduleName (Node.value node) }
                in
                ( checkPlace node here, here )
            )
        |> Rule.withImportVisitor (\node context -> ( checkImport node context, context ))
        |> Rule.fromModuleRuleSchema


noAreasFile : String
noAreasFile =
    "There is no such file."


{-| The subjects of the areas file, or why it cannot be read.
-}
subjectsIn : List String -> Result String (Dict String Area)
subjectsIn files =
    case files of
        [] ->
            Err noAreasFile

        text :: _ ->
            Decode.decodeString subjectsDecoder text
                |> Result.mapError Decode.errorToString


subjectsDecoder : Decoder (Dict String Area)
subjectsDecoder =
    Decode.field "areas" (Decode.dict areaDecoder)
        |> Decode.map
            (Dict.toList
                >> List.filterMap (\( name, subject ) -> Maybe.map (Tuple.pair name) subject)
                >> Dict.fromList
            )


{-| Nothing for an area without `may_use`, which is no subject.
-}
areaDecoder : Decoder (Maybe Area)
areaDecoder =
    Decode.map3 (\dirs mayUse within -> Maybe.map (\used -> Area dirs used within) mayUse)
        (Decode.map (Maybe.withDefault []) (optionalField "dirs" (Decode.list Decode.string)))
        (optionalField "may_use" (Decode.list Decode.string))
        (Decode.map (Maybe.withDefault Dict.empty) (optionalField "within" (Decode.dict (Decode.list Decode.string))))


{-| Nothing when the object has no such field. A field of the wrong shape fails,
and so does a value that is not an object.
-}
optionalField : String -> Decoder a -> Decoder (Maybe a)
optionalField field decoder =
    Decode.dict Decode.value
        |> Decode.andThen
            (\fields ->
                if Dict.member field fields then
                    Decode.map Just (Decode.field field decoder)

                else
                    Decode.succeed Nothing
            )


{-| The area whose folder holds the module.
-}
areaOf : Dict String Area -> List String -> Maybe ( String, Area )
areaOf areas name =
    areas
        |> Dict.toList
        |> List.filter (\( _, area ) -> List.any (\dir -> String.startsWith dir ("web/src/" ++ String.join "/" name)) area.dirs)
        |> List.head


checkPlace : Node Module -> Context -> List (Error {})
checkPlace node context =
    case context.areas of
        Err reason ->
            [ Rule.error
                { message = ".beads/workflow-project-areas.json is missing or cannot be read"
                , details = [ reason ]
                }
                (Node.range node)
            ]

        Ok areas ->
            if context.from == [ "Main" ] || areaOf areas context.from /= Nothing then
                []

            else
                [ Rule.error
                    { message = String.join "." context.from ++ " stands in no area"
                    , details = [ "Move it to the folder of the area it is about. The areas are in .beads/workflow-project-areas.json." ]
                    }
                    (Node.range node)
                ]


checkImport : Node Import -> Context -> List (Error {})
checkImport node context =
    case context.areas of
        Err _ ->
            []

        Ok areas ->
            checkUse areas context.from (Node.value node).moduleName


checkUse : Dict String Area -> List String -> Node (List String) -> List (Error {})
checkUse areas importer name =
    case ( areaOf areas importer, areaOf areas (Node.value name) ) of
        ( Just ( from, area ), Just ( used, _ ) ) ->
            if from /= used then
                refuse name from used area.mayUse

            else
                case ( part area importer, part area (Node.value name) ) of
                    ( Just inside, Just other ) ->
                        if inside == other then
                            []

                        else
                            refuse name (from ++ "/" ++ inside) other (Maybe.withDefault [] (Dict.get inside area.within))

                    _ ->
                        []

        _ ->
            []


{-| The folder inside the area that holds the module, if the area has a
`within`. A module right in the area counts as a folder of its own name.
-}
part : Area -> List String -> Maybe String
part area name =
    if Dict.isEmpty area.within then
        Nothing

    else
        List.head (List.drop 1 name)


refuse : Node (List String) -> String -> String -> List String -> List (Error {})
refuse name from used allowed =
    if List.member used allowed then
        []

    else
        [ Rule.error
            { message = from ++ " may not use " ++ used
            , details = [ from ++ " may use: " ++ listed allowed ++ ". The areas are in .beads/workflow-project-areas.json." ]
            }
            (Node.range name)
        ]


listed : List String -> String
listed names =
    if List.isEmpty names then
        "nothing"

    else
        String.join ", " names
