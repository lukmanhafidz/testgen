package bodygen

import (
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
)

var readMethodPrefixes = []string{
	"Find",
	"Get",
	"Fetch",
	"Load",
	"Query",
	"Read",
	"Scan",
	"Lookup",
}

func hasReadPrefix(methodName string) bool {
	for _, prefix := range readMethodPrefixes {
		if strings.HasPrefix(methodName, prefix) {
			return true
		}
	}

	return false
}

func mockReceiverExpr(varExpr string) *jen.Statement {
	parts := strings.Split(varExpr, ".")
	stmt := jen.Id(parts[0])
	for _, part := range parts[1:] {
		stmt = stmt.Dot(part)
	}

	return stmt
}

func findMatchingModelVar(ref models.MockTypeRef, methodIdent string, modelVars []models.ModelVar) (models.ModelVar, bool) {
	if ref.TypeName == "" {
		return models.ModelVar{}, false
	}

	for _, mv := range modelVars {
		if mv.MethodName == methodIdent && modelVarMatchesRef(mv, ref) {
			return mv, true
		}
	}

	for _, mv := range modelVars {
		if modelVarMatchesRef(mv, ref) {
			return mv, true
		}
	}

	var typeMatches []models.ModelVar
	for _, mv := range modelVars {
		if mv.TypeName == ref.TypeName {
			typeMatches = append(typeMatches, mv)
		}
	}

	if len(typeMatches) == 1 {
		return typeMatches[0], true
	}

	return models.ModelVar{}, false
}

func modelVarMatchesRef(mv models.ModelVar, ref models.MockTypeRef) bool {
	if mv.TypeName != ref.TypeName {
		return false
	}

	if mv.ImportPath != "" && ref.ImportPath != "" {
		return mv.ImportPath == ref.ImportPath
	}

	return mv.PkgName == ref.PkgName
}

func registerRefImport(ref models.MockTypeRef, targetFile *jen.File) {
	if targetFile == nil || ref.ImportPath == "" {
		return
	}

	if ref.ImportAlias != "" {
		targetFile.ImportAlias(ref.ImportPath, ref.ImportAlias)
	} else if ref.PkgName != "" {
		targetFile.ImportName(ref.ImportPath, ref.PkgName)
	}
}

func baseTypeCodeForRef(ref models.MockTypeRef, targetFile *jen.File) *jen.Statement {
	if ref.ImportPath != "" && ref.TypeName != "" {
		registerRefImport(ref, targetFile)
		return jen.Qual(ref.ImportPath, ref.TypeName)
	}

	if ref.PkgName != "" && ref.TypeName != "" {
		return jen.Id(ref.PkgName).Dot(ref.TypeName)
	}

	if ref.BuiltinName != "" {
		return jen.Id(ref.BuiltinName)
	}

	return jen.Any()
}

func typeCodeForRef(ref models.MockTypeRef, targetFile *jen.File) jen.Code {
	base := baseTypeCodeForRef(ref, targetFile)
	if ref.IsSlice && ref.IsPtr {
		return jen.Op("*").Index().Add(base)
	}

	if ref.IsSlice {
		return jen.Index().Add(base)
	}

	if ref.IsPtr {
		return jen.Op("*").Add(base)
	}

	return base
}

func valueExprForTypeRef(ref models.MockTypeRef, methodIdent string, modelVars []models.ModelVar, targetFile *jen.File) jen.Code {
	if ref.IsError {
		return jen.Nil()
	}

	if ref.IsContext {
		return jen.Id("ctx")
	}

	if ref.BuiltinName != "" {
		if ref.IsPtr || ref.IsSlice {
			return jen.Nil()
		}

		return builtinZeroExpr(ref.BuiltinName)
	}

	if ref.TypeName == "" {
		return jen.Nil()
	}

	if mv, ok := findMatchingModelVar(ref, methodIdent, modelVars); ok {
		if mv.ImportPath != "" {
			if mv.ImportAlias != "" {
				targetFile.ImportAlias(mv.ImportPath, mv.ImportAlias)
			} else if mv.PkgName != "" {
				targetFile.ImportName(mv.ImportPath, mv.PkgName)
			}
		}

		if ref.IsSlice && ref.IsPtr {
			return jen.Op("&").Index().Add(baseTypeCodeForRef(ref, targetFile)).Values(jen.Id(mv.VarName))
		}

		if ref.IsSlice {
			return jen.Index().Add(baseTypeCodeForRef(ref, targetFile)).Values(jen.Id(mv.VarName))
		}

		if ref.IsPtr {
			return jen.Op("&").Id(mv.VarName)
		}

		return jen.Id(mv.VarName)
	}

	if ref.IsPtr || ref.IsSlice {
		return jen.Nil()
	}

	return baseTypeCodeForRef(ref, targetFile).Op("{}")
}

func builtinZeroExpr(name string) jen.Code {
	switch name {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"byte", "rune", "float32", "float64":
		return jen.Lit(0)
	case "string":
		return jen.Lit("")
	case "bool":
		return jen.False()
	default:
		return jen.Nil()
	}
}
