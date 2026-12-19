// The fact extractor of the formal-layer gate. Dafny loads it with --plugin <dll>,<output>; it
// reads the parsed program before resolution and writes the facts that the gate's rules read: the
// tokens of each file from Dafny's own scanner, the includes, the modules with their declarations,
// and every node of the parse tree with the features that the allowed subset forbids. It decides
// nothing: the standalone dafnygate reference gate applies the rules.

using System.Text.Json;
using System.Text.Json.Serialization;
using Microsoft.Dafny;
using Microsoft.Dafny.Plugins;

public sealed class FormalGateFacts : PluginConfiguration {
  private string output = "";

  public override void ParseArguments(string[] args) {
    if (args.Length != 1) {
      throw new ArgumentException("formalgate facts: pass one argument, the output file");
    }
    output = args[0];
  }

  public override Rewriter[] GetRewriters(ErrorReporter reporter) {
    return new Rewriter[] { new FactsRewriter(reporter, output) };
  }
}

internal sealed class FactsRewriter : Rewriter {
  private readonly string output;
  private Collector collector;
  private object facts;

  public FactsRewriter(ErrorReporter reporter, string output) : base(reporter) {
    this.output = output;
  }

  public override void PreResolve(ModuleDefinition module) {
    if (!module.IsDefaultModule) {
      return;
    }
    collector = new Collector();
    facts = collector.Collect(module);
    File.WriteAllText(output, JsonSerializer.Serialize(facts));
  }

  public override void PostResolve(ModuleDefinition module) {
    if (collector == null || facts == null || Reporter.HasErrors) {
      return;
    }
    if (collector.AttachResolvedTypes(module)) {
      File.WriteAllText(output, JsonSerializer.Serialize(facts));
    }
  }
}

internal sealed class FactParam {
  public string name { get; init; } = "";
  public string type { get; init; } = "";
  [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)]
  public string resolvedType { get; set; }
}

internal sealed class Collector {
  // Token kinds of the Dafny 4.11.0 scanner, from the constants of Microsoft.Dafny.Parser.
  private const int KindIdent = 1, KindDigits = 2, KindHexDigits = 3, KindRealNumber = 4;
  private const int KindArray = 5, KindBitVector = 6, KindChar = 24, KindString = 25;

  private readonly Dictionary<string, object> files = new();
  private readonly List<object> includes = new();
  private readonly List<object> modules = new();
  private readonly List<object> nodes = new();
  private readonly Dictionary<(string Module, string Member, int Line), List<FactParam>> memberParams = new();

  public object Collect(ModuleDefinition root) {
    foreach (var child in root.PreResolveChildren) {
      if (child == null) {
        continue;
      }
      AddFileTokens(child.StartToken);
      if (child is Include include) {
        includes.Add(new {
          from = include.IncluderFilename?.LocalPath ?? "",
          to = include.IncludedFilename?.LocalPath ?? "",
          line = include.StartToken?.line ?? 0,
        });
      }
    }
    Walk(root, "");
    foreach (var decl in root.TopLevelDecls) {
      if (decl is LiteralModuleDecl literal) {
        AddModule(literal, "");
      }
    }
    return new { files, includes, modules, nodes };
  }

  private static string FileOf(INode node) {
    var token = node.StartToken;
    return token == null || token == Token.NoToken ? "" : token.Filepath ?? "";
  }

  private void AddFileTokens(Token start) {
    if (start == null || start == Token.NoToken || string.IsNullOrEmpty(start.Filepath)) {
      return;
    }
    var path = start.Filepath;
    if (files.ContainsKey(path)) {
      return;
    }
    var first = start;
    while (first.Prev != null && first.Prev.kind != 0 && first.Prev.Filepath == path) {
      first = first.Prev;
    }
    var tokens = new List<object>();
    for (var t = first; t != null && t.kind != 0 && t.Filepath == path; t = t.Next) {
      tokens.Add(new object[] { t.line, t.col, TokenClass(t.kind), t.val });
    }
    files[path] = new { tokens };
  }

  private static string TokenClass(int kind) {
    return kind switch {
      KindIdent => "ident",
      KindDigits or KindHexDigits or KindRealNumber => "number",
      KindArray => "array",
      KindBitVector => "bv",
      KindChar => "char",
      KindString => "string",
      _ => "symbol",
    };
  }

  private void Walk(INode node, string parentFile) {
    var file = FileOf(node);
    if (file == "") {
      file = parentFile;
    }
    nodes.Add(new { kind = node.GetType().Name, file, line = node.StartToken?.line ?? 0, features = Features(node) });
    foreach (var child in node.PreResolveChildren) {
      if (child != null) {
        Walk(child, file);
      }
    }
  }

  // Features are the parts of an allowed node kind that the allowed subset still forbids.
  private static List<string> Features(INode node) {
    var features = new List<string>();
    void Add(bool present, string name) {
      if (present) {
        features.Add(name);
      }
    }
    switch (node) {
      case Function f:
        Add(f.Reads?.Expressions?.Count > 0, "reads");
        Add(f.ByMethodBody != null, "by-method");
        Add(f.HasStaticKeyword, "static");
        Add(f.IsOpaque, "opaque");
        break;
      case MethodOrConstructor m:
        Add(m.Mod?.Expressions?.Count > 0, "modifies");
        Add(m.Reads?.Expressions?.Count > 0, "reads");
        Add(m.HasStaticKeyword, "static");
        Add(m.IsOpaque, "opaque");
        break;
      case ConstantField c:
        Add(c.HasStaticKeyword, "static");
        Add(c.IsOpaque, "opaque");
        break;
      case LoopStmt loop:
        Add(loop.Mod?.Expressions?.Count > 0, "modifies");
        break;
      case LambdaExpr lambda:
        Add(lambda.Reads?.Expressions?.Count > 0, "reads");
        break;
      case LiteralModuleDecl literal:
        Add(literal.ModuleDef.EnclosingModule != null && !literal.ModuleDef.EnclosingModule.IsDefaultModule, "nested");
        Add(literal.ModuleDef.PrefixIds.Count > 0, "prefixed");
        break;
      case AliasModuleDecl alias:
        Add(alias.TargetQId.Path.Count != 1 || alias.Name != alias.TargetQId.Path[0].Value, "alias");
        break;
    }
    if (node is TopLevelDeclWithMembers holder && node is not DefaultClassDecl) {
      Add(holder.Members.Count > 0, "members");
    }
    if (node is TopLevelDecl top && top is not LiteralModuleDecl && top.EnclosingModuleDefinition is { IsDefaultModule: true }) {
      Add(top is not DefaultClassDecl outside || outside.Members.Count > 0, "top-level");
    }
    return features;
  }

  private void AddModule(LiteralModuleDecl literal, string parent) {
    var def = literal.ModuleDef;
    var imports = new List<object>();
    var decls = new List<object>();
    foreach (var decl in def.SourceDecls) {
      switch (decl) {
        case AliasModuleDecl alias:
          imports.Add(new {
            target = string.Join(".", alias.TargetQId.Path.Select(p => p.Value)),
            opened = alias.Opened,
            line = alias.StartToken?.line ?? 0,
          });
          break;
        case LiteralModuleDecl nested:
          AddModule(nested, def.Name);
          break;
        case DefaultClassDecl:
          break;
        default:
          decls.Add(new {
            kind = decl is DatatypeDecl ? "datatype" : "type",
            name = decl.Name,
            line = decl.StartToken?.line ?? 0,
            ghost = false,
            body = decl is not AbstractTypeDecl,
            typeParams = decl.TypeArgs.Count,
            @params = new List<object>(),
            requires = new List<object>(),
            ensures = new List<object>(),
          });
          break;
      }
    }
    if (def.DefaultClass != null) {
      decls.AddRange(def.DefaultClass.Members.Select(m => MemberFacts(def.Name, m)));
    }
    modules.Add(new {
      name = def.Name,
      file = FileOf(literal),
      line = literal.StartToken?.line ?? 0,
      col = literal.StartToken?.col ?? 0,
      endLine = literal.EndToken?.line ?? 0,
      endCol = literal.EndToken?.col ?? 0,
      @abstract = def.ModuleKind == ModuleKindEnum.Abstract,
      refines = def.Implements?.Target != null ? string.Join(".", def.Implements.Target.Path.Select(p => p.Value)) : "",
      parent,
      imports,
      decls,
    });
  }

  private object MemberFacts(string moduleName, MemberDecl member) {
    var kind = member switch {
      Lemma => "lemma",
      Method => "method",
      Predicate => "predicate",
      Function => "function",
      ConstantField => "const",
      _ => "other",
    };
    var body = member switch {
      MethodOrConstructor m => m.Body != null,
      Function f => f.Body != null,
      ConstantField c => c.Rhs != null,
      _ => false,
    };
    List<Formal> ins = member switch {
      MethodOrConstructor m => m.Ins,
      Function f => f.Ins,
      _ => new List<Formal>(),
    };
    List<AttributedExpression> req = member switch {
      MethodOrConstructor m => m.Req,
      Function f => f.Req,
      _ => new List<AttributedExpression>(),
    };
    List<AttributedExpression> ens = member switch {
      MethodOrConstructor m => m.Ens,
      Function f => f.Ens,
      _ => new List<AttributedExpression>(),
    };
    var typeParams = member switch {
      MethodOrConstructor m => m.TypeArgs,
      Function f => f.TypeArgs,
      _ => new List<TypeParameter>(),
    };
    var line = member.StartToken?.line ?? 0;
    var paramFacts = ins.Select(p => new FactParam { name = p.Name, type = p.Type?.ToString() ?? "" }).ToList();
    if (paramFacts.Count > 0) {
      memberParams[(moduleName, member.Name, line)] = paramFacts;
    }
    return new {
      kind,
      name = member.Name,
      line,
      ghost = member.IsGhost,
      body,
      typeParams = typeParams.Count,
      binders = typeParams.Select(FormatBinder).ToList(),
      @params = paramFacts,
      requires = req.Select(ClauseFacts).ToList(),
      ensures = ens.Select(ClauseFacts).ToList(),
    };
  }

  public bool AttachResolvedTypes(ModuleDefinition module) {
    if (module == null) {
      return false;
    }
    var updated = false;
    foreach (var decl in module.TopLevelDecls) {
      if (decl is LiteralModuleDecl literal) {
        updated |= AttachResolvedTypes(literal.ModuleDef);
      }
    }
    if (module.DefaultClass == null) {
      return updated;
    }
    foreach (var member in module.DefaultClass.Members) {
      var key = (module.Name, member.Name, member.StartToken?.line ?? 0);
      if (!memberParams.TryGetValue(key, out var paramFacts)) {
        continue;
      }
      List<Formal> ins = member switch {
        MethodOrConstructor m => m.Ins,
        Function f => f.Ins,
        _ => new List<Formal>(),
      };
      for (var i = 0; i < paramFacts.Count && i < ins.Count; i++) {
        var resolved = CanonicalResolvedType(ins[i].Type);
        if (resolved != "") {
          paramFacts[i].resolvedType = resolved;
          updated = true;
        }
      }
    }
    return updated;
  }

  // FormatBinder preserves non-variant binders without type bounds, including their canonical
  // characteristics such as (==), (0), (00) and (!new). Variance or type bounds emit "".
  private static string FormatBinder(TypeParameter t) {
    if (t.VarianceSyntax != TPVarianceSyntax.NonVariant_Strict || t.TypeBounds.Count > 0) {
      return "";
    }
    var parts = new List<string>();
    if (t.Characteristics.EqualitySupport == TypeParameter.EqualitySupportValue.Required) {
      parts.Add("==");
    }
    if (t.Characteristics.AutoInit == Microsoft.Dafny.Type.AutoInitInfo.CompilableValue) {
      parts.Add("0");
    } else if (t.Characteristics.AutoInit == Microsoft.Dafny.Type.AutoInitInfo.Nonempty) {
      parts.Add("00");
    }
    if (t.Characteristics.ContainsNoReferenceTypes) {
      parts.Add("!new");
    }
    return parts.Count == 0 ? t.Name : $"{t.Name}({string.Join(",", parts)})";
  }

  // CanonicalResolvedType formats a resolved type after expanding non-constraining synonyms while
  // keeping subset-type constraints intact, so module-qualified and opened spellings match without
  // collapsing subset types onto their base types.
  private static string CanonicalResolvedType(Microsoft.Dafny.Type type) {
    if (type == null) {
      return "";
    }
    type = type.NormalizeExpandKeepConstraints();
    if (type.IsTypeParameter) {
      return "#" + type.AsTypeParameter.Name;
    }
    return type switch {
      BoolType => "bool",
      IntType => "int",
      CharType => "char",
      RealType => "real",
      SeqType seq => $"seq<{CanonicalResolvedType(seq.Arg)}>",
      SetType set => $"{(set.Finite ? "set" : "iset")}<{CanonicalResolvedType(set.Arg)}>",
      MapType map => $"{(map.Finite ? "map" : "imap")}<{CanonicalResolvedType(map.Domain)},{CanonicalResolvedType(map.Range)}>",
      ArrowType arrow => $"({string.Join(",", arrow.Args.Select(CanonicalResolvedType))})->{CanonicalResolvedType(arrow.Result)}",
      UserDefinedType udt when udt.ResolvedClass != null => udt.TypeArgs.Count == 0
        ? udt.ResolvedClass.FullDafnyName
        : $"{udt.ResolvedClass.FullDafnyName}<{string.Join(",", udt.TypeArgs.Select(CanonicalResolvedType))}>",
      _ => type.ToString() ?? "",
    };
  }

  // ClauseFacts reads a clause as a call: the name that it calls and the names that it passes.
  // A clause that is not one call of a plain name has an empty call.
  private static object ClauseFacts(AttributedExpression clause) {
    var e = clause.E;
    while (e is ParensExpression parens) {
      e = parens.E;
    }
    var call = "";
    var args = new List<string>();
    var typeArgs = new List<string>();
    if (e is ApplySuffix apply && apply.Lhs is NameSegment callee) {
      call = callee.Name;
      if (callee.OptTypeArguments != null) {
        typeArgs.AddRange(callee.OptTypeArguments.Select(t => t.ToString() ?? ""));
      }
      foreach (var binding in apply.Bindings.ArgumentBindings) {
        var arg = binding.Actual;
        while (arg is ParensExpression inner) {
          arg = inner.E;
        }
        args.Add(binding.FormalParameterName == null && arg is NameSegment { OptTypeArguments: null } name ? name.Name : "");
      }
    }
    return new { call, args, typeArgs };
  }
}
