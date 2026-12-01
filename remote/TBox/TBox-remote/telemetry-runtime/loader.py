# Python 2.7/3 loader. Product modules exist only in this process, never on disk.
import sys, os, json, types, ctypes
try:
    ctypes.CDLL(None).prctl(4, 0, 0, 0, 0)
except AttributeError:
    pass
with os.fdopen(3, 'rb') as stream:
    package = json.loads(stream.read().decode('utf-8'))
sys.dont_write_bytecode = True
sys.path = [p for p in sys.path if p and p != os.getcwd() and '/vi-remote/bin' not in p]
class Modules(object):
    def find_module(self, name, path=None):
        return self if name in package['modules'] else None
    def load_module(self, name):
        if name in sys.modules: return sys.modules[name]
        module = types.ModuleType(name)
        module.__file__ = '<r>'
        module.__loader__ = self
        sys.modules[name] = module
        try:
            exec(compile(package['modules'][name], '<r>', 'exec'), module.__dict__)
        except BaseException:
            del sys.modules[name]
            raise
        return module
    def find_spec(self, name, path=None, target=None):
        if name not in package['modules']: return None
        import importlib.util
        return importlib.util.spec_from_loader(name, self)
    def create_module(self, spec): return None
    def exec_module(self, module):
        module.__file__ = '<r>'
        exec(compile(package['modules'][module.__name__], '<r>', 'exec'), module.__dict__)
sys.meta_path.insert(0, Modules())
data = types.ModuleType('_rdata')
data.plans = package['plans']
sys.modules['_rdata'] = data
entry = sys.argv[1]
sys.argv = sys.argv[1:]
if entry == 'r00':
    for name in package['modules']: __import__(name)
else:
    source = package['entries'][entry]
    exec(compile(source, '<r>', 'exec'), {'__name__':'__main__', '__file__':'<r>'})
